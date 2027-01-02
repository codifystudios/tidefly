package rollout

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"gorm.io/gorm"

	"github.com/codifystudios/tidefly/internal/plane/infra/ingress"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/manifest"
	"github.com/codifystudios/tidefly/internal/plane/models"
)

// Update brings the containers of a service to resolved, by its strategy. A
// service with volumes is recreated instead of rolled: two containers would
// write the same data. started runs once a new container does.
func Update(
	ctx context.Context, db *gorm.DB, rt runtime.Runtime, routes ingress.Adapter,
	svc *models.Service, resolved *manifest.ResolvedManifest, started func() error,
) error {
	switch {
	case resolved.Scaling.Strategy == "blue-green":
		if err := BlueGreen(ctx, db, rt, routes, svc, resolved); err != nil {
			return err
		}
		if started != nil {
			return started()
		}
		return nil
	case resolved.Scaling.Strategy == "recreate" || len(resolved.Container.Volumes) > 0:
		return Recreate(ctx, db, rt, svc, resolved, started)
	default:
		return Rolling(ctx, db, rt, svc, resolved, started)
	}
}

// Rolling replaces the containers one by one: a new one has to be ready and to
// get traffic before an old one goes. If one does not get there, the remaining
// old ones stay.
func Rolling(
	ctx context.Context, db *gorm.DB, rt runtime.Runtime, svc *models.Service, resolved *manifest.ResolvedManifest,
	started func() error,
) error {
	containers, err := rt.ListContainers(ctx, true)
	if err != nil {
		return fmt.Errorf("list containers: %w", err)
	}
	old := manifest.Others(containers, svc.ID.String())
	current, _ := manifest.Slots(svc, old)
	running := 0
	for _, c := range current {
		if c.Status == runtime.StatusRunning {
			running++
		}
	}
	// Nothing serves, so there is nothing to keep up.
	if running == 0 {
		return Recreate(ctx, db, rt, svc, resolved, started)
	}
	// What serves nobody goes first.
	slices.SortStableFunc(old, func(a, b runtime.Container) int {
		return serves(svc, a) - serves(svc, b)
	})

	network, err := manifest.Network(ctx, db, rt, svc.ProjectID)
	if err != nil {
		return err
	}
	lowest, highest := manifest.ReplicaRange(resolved.Scaling)
	for i := range min(max(running, lowest), highest) {
		name, err := freeName(ctx, db, rt, svc)
		if err != nil {
			return err
		}
		spec, err := manifest.Container(svc, resolved, name, network, rt.Type() == runtime.RuntimePodman)
		if err != nil {
			return err
		}
		if i == 0 {
			// A bad image leaves the old containers alone.
			if err := rt.PullImage(ctx, spec.Image); err != nil {
				return err
			}
		}
		if err := manifest.StartSlot(ctx, rt, spec); err != nil {
			// A create that failed halfway leaves a container behind.
			drop(ctx, rt, []string{name})
			return fmt.Errorf("start %q, the old containers stay: %w", name, err)
		}
		if i == 0 && started != nil {
			if err := started(); err != nil {
				return err
			}
		}
		if len(old) > 0 {
			if err := Retire(ctx, db, rt, svc, old[0].ID); err != nil {
				return fmt.Errorf("retire %q: %w", old[0].Name, err)
			}
			old = old[1:]
		}
	}
	for _, c := range old {
		if err := Retire(ctx, db, rt, svc, c.ID); err != nil {
			return fmt.Errorf("retire %q: %w", c.Name, err)
		}
	}
	return manifest.RefreshPorts(ctx, db, rt, svc)
}

// serves is 1 for a running container of the serving slot, 0 otherwise.
func serves(svc *models.Service, c runtime.Container) int {
	if c.Status == runtime.StatusRunning && c.Labels[manifest.LabelSlot] == svc.ActiveSlotName {
		return 1
	}
	return 0
}

// freeName returns the name of the service if no container has it, otherwise the
// next replica name.
func freeName(ctx context.Context, db *gorm.DB, rt runtime.Runtime, svc *models.Service) (string, error) {
	list, err := rt.ListAllContainers(ctx)
	if err != nil {
		return "", fmt.Errorf("list containers: %w", err)
	}
	taken := slices.ContainsFunc(list, func(c runtime.Container) bool { return strings.EqualFold(c.Name, svc.Name) })
	if !taken && manifest.Free(ctx, db, rt, svc, svc.Name) == nil {
		return svc.Name, nil
	}
	return manifest.NextReplica(ctx, db, rt, svc)
}
