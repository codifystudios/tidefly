package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/google/uuid"
	"github.com/riverqueue/river"
	"gorm.io/gorm"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/manifest"
	"github.com/codifystudios/tidefly/internal/plane/models"
	"github.com/codifystudios/tidefly/internal/plane/secret"
)

var errStackRefused = errors.New("stack refused")

// cancelRefusal stops the job for what a retry cannot change.
func cancelRefusal(err error) error {
	if errors.Is(err, errStackRefused) || errors.Is(err, ErrVolumeRefused) ||
		errors.Is(err, manifest.ErrNameRefused) || errors.Is(err, manifest.ErrDomainRefused) || errors.Is(err, runtime.ErrNameTaken) ||
		errors.Is(err, manifest.ErrUnhealthy) || errors.Is(err, secret.ErrMissing) {
		return river.JobCancel(err)
	}
	return err
}

// StackServices returns one service per manifest. The first is svc; the others
// get IDs derived from it, so a retried job finds them again.
//
// A stack is checked as a whole before anything is written. Each service gets its
// manifest right away: the reconciler deletes services that have none, and can
// restart a failed one that does.
func StackServices(
	ctx context.Context, db *gorm.DB, rt runtime.Runtime, svc models.Service, manifests []*manifest.ServiceManifest,
) ([]models.Service, error) {
	if len(manifests) == 1 {
		return []models.Service{svc}, nil
	}
	ids := make([]uuid.UUID, len(manifests))
	for i, m := range manifests {
		if ids[i] = svc.ID; i > 0 {
			ids[i] = uuid.NewSHA1(svc.ID, []byte(m.Metadata.Name))
		}
		if err := checkStackService(ctx, db, rt, svc.ProjectID, ids[i], m); err != nil {
			return nil, cancelRefusal(err)
		}
	}
	// One exposed service puts the stack on the proxy network.
	public := svc.ProjectID == "" || slices.ContainsFunc(manifests, func(m *manifest.ServiceManifest) bool {
		return m.Spec.Expose != nil
	})
	for _, m := range manifests {
		if err := manifest.CheckKeys(ctx, db, m.Spec.Link, public); err != nil {
			return nil, cancelRefusal(err)
		}
	}
	// Domains first: a refusal here must not leave volumes claimed.
	domains := map[string]bool{}
	for i, m := range manifests {
		domain := m.Spec.Expose.Host()
		if domains[domain] {
			return nil, cancelRefusal(fmt.Errorf("%w: %q is asked for twice", manifest.ErrDomainRefused, domain))
		}
		domains[domain] = domain != ""
		if err := manifest.ClaimDomain(ctx, db, ids[i], domain); err != nil {
			return nil, cancelRefusal(err)
		}
	}
	for _, m := range manifests {
		if err := ClaimVolumes(ctx, db, svc.ProjectID, m.Spec.Container.Volumes); err != nil {
			return nil, cancelRefusal(err)
		}
	}
	services := make([]models.Service, len(manifests))
	err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for i, m := range manifests {
			raw, err := json.Marshal(m)
			if err != nil {
				return err
			}
			services[i] = models.Service{ID: ids[i]}
			if err := tx.Attrs(models.Service{
				ProjectID: svc.ProjectID, ManifestService: true, Status: models.ServiceStatusDeploying,
			}).Assign(models.Service{Name: m.Metadata.Name, ManifestJSON: string(raw)}).
				FirstOrCreate(&services[i], "id = ?", ids[i]).Error; err != nil {
				return fmt.Errorf("save service %q: %w", m.Metadata.Name, err)
			}
		}
		return nil
	})
	return services, err
}

func checkStackService(
	ctx context.Context, db *gorm.DB, rt runtime.Runtime, projectID string, id uuid.UUID, m *manifest.ServiceManifest,
) error {
	resolved, err := manifest.Resolve(m)
	if err != nil {
		return fmt.Errorf("%w: %w", errStackRefused, err)
	}
	public := resolved.Exposed || projectID == ""
	svc := &models.Service{ID: id, Name: resolved.Name}
	if err := manifest.CheckName(ctx, db, rt, svc, public); err != nil {
		return err
	}
	return CheckVolumes(ctx, db, rt, projectID, resolved.Container.Volumes)
}

// removeStackNetwork drops the network of a stack. The runtime refuses while
// another service of the stack is still on it.
func (h *ServiceWorkers) removeStackNetwork(ctx context.Context, rt runtime.Runtime, svc *models.Service) {
	var m manifest.ServiceManifest
	if json.Unmarshal([]byte(svc.ManifestJSON), &m) == nil && m.Spec.Link != nil {
		_ = rt.DeleteNetwork(ctx, m.Spec.Link.Network)
	}
}
