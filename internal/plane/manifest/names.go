package manifest

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"gorm.io/gorm"

	"github.com/codifystudios/tidefly/internal/plane/hosts"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/models"
)

// ErrNameRefused marks a name under which a service would take the place of
// something else, as a container or in DNS.
var ErrNameRefused = errors.New("name refused")

// infraHosts are names by which Tidefly reaches its own containers over the
// proxy network, on current or older installations.
var infraHosts = []string{"backend", "crowdsec", "postgres", "traefik"}

// CheckName refuses the name of a new service when it is taken or reserved. A
// public service joins the proxy network.
func CheckName(ctx context.Context, db *gorm.DB, rt runtime.Runtime, svc *models.Service, public bool) error {
	name := strings.ToLower(svc.Name)
	if !hosts.ValidName(svc.Name) {
		return fmt.Errorf("%w: %q may only have letters, digits, - and _", ErrNameRefused, svc.Name)
	}
	if strings.HasPrefix(name, "tidefly_") || (public && slices.Contains(infraHosts, name)) {
		return fmt.Errorf("%w: %q is reserved", ErrNameRefused, svc.Name)
	}
	if public {
		if err := freeOfKeys(ctx, db, svc); err != nil {
			return err
		}
	}
	return Free(ctx, db, rt, svc, svc.Name)
}

// Free checks that no other service and no container of one has the name. DNS
// ignores case, so the check does too.
func Free(ctx context.Context, db *gorm.DB, rt runtime.Runtime, svc *models.Service, name string) error {
	var taken int64
	if err := db.WithContext(ctx).Model(&models.Service{}).
		Where("lower(name) = lower(?) AND id <> ?", name, svc.ID).Count(&taken).Error; err != nil {
		return fmt.Errorf("check name: %w", err)
	}
	if taken > 0 {
		return fmt.Errorf("%w: a service named %q already exists", ErrNameRefused, name)
	}
	list, err := rt.ListAllContainers(ctx)
	if err != nil {
		return fmt.Errorf("list containers: %w", err)
	}
	for _, c := range list {
		if strings.EqualFold(c.Name, name) && c.Labels[runtime.LabelServiceID] != svc.ID.String() {
			return fmt.Errorf("%w: a container named %q already exists", ErrNameRefused, name)
		}
	}
	return nil
}

// NextReplica returns the first <service>-N that neither a container nor
// another service has.
func NextReplica(ctx context.Context, db *gorm.DB, rt runtime.Runtime, svc *models.Service) (string, error) {
	list, err := rt.ListAllContainers(ctx)
	if err != nil {
		return "", fmt.Errorf("list containers: %w", err)
	}
	for n := 2; ; n++ {
		name := fmt.Sprintf("%s-%d", svc.Name, n)
		if slices.ContainsFunc(list, func(c runtime.Container) bool { return strings.EqualFold(c.Name, name) }) {
			continue
		}
		err := Free(ctx, db, rt, svc, name)
		if !errors.Is(err, ErrNameRefused) {
			return name, err
		}
	}
}
