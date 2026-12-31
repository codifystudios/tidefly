package rollout

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/manifest"
	"github.com/codifystudios/tidefly/internal/plane/models"
)

// Remove removes the containers of one service. Names are chosen by users, so
// only the ID label identifies them.
func Remove(ctx context.Context, db *gorm.DB, rt runtime.Runtime, svc *models.Service) error {
	containers, err := rt.ListContainers(ctx, true)
	if err != nil {
		return fmt.Errorf("list containers: %w", err)
	}
	var failed []error
	for _, c := range manifest.Others(containers, svc.ID.String()) {
		failed = append(failed, discard(ctx, rt, c.ID))
	}
	return errors.Join(append(failed, manifest.RefreshPorts(ctx, db, rt, svc))...)
}

// Recreate replaces the containers of a service with a single new one. The image
// is fetched first: a bad one leaves the old containers alone. started runs
// once the new container does, before anything else can fail.
func Recreate(
	ctx context.Context, db *gorm.DB, rt runtime.Runtime, svc *models.Service, resolved *manifest.ResolvedManifest,
	started func() error,
) error {
	network, err := manifest.Network(ctx, db, rt, svc.ProjectID)
	if err != nil {
		return err
	}
	if err := manifest.Free(ctx, db, rt, svc, svc.Name); err != nil {
		return err
	}
	spec, err := manifest.Container(svc, resolved, svc.Name, network, rt.Type() == runtime.RuntimePodman)
	if err != nil {
		return err
	}
	if err := rt.PullImage(ctx, spec.Image); err != nil {
		return err
	}
	if err := Remove(ctx, db, rt, svc); err != nil {
		return err
	}
	if err := rt.CreateContainer(ctx, spec); err != nil {
		return fmt.Errorf("create container: %w", err)
	}
	if started != nil {
		if err := started(); err != nil {
			return err
		}
	}
	return manifest.RefreshPorts(ctx, db, rt, svc)
}

// AddReplica starts one more container of a service.
func AddReplica(
	ctx context.Context, db *gorm.DB, rt runtime.Runtime, svc *models.Service, resolved *manifest.ResolvedManifest,
) error {
	network, err := manifest.Network(ctx, db, rt, svc.ProjectID)
	if err != nil {
		return err
	}
	name, err := manifest.NextReplica(ctx, db, rt, svc)
	if err != nil {
		return err
	}
	spec, err := manifest.Container(svc, resolved, name, network, rt.Type() == runtime.RuntimePodman)
	if err != nil {
		return err
	}
	if err := rt.CreateContainer(ctx, spec); err != nil {
		return err
	}
	return manifest.RefreshPorts(ctx, db, rt, svc)
}

// Retire takes the traffic off one container and removes it.
func Retire(ctx context.Context, db *gorm.DB, rt runtime.Runtime, svc *models.Service, id string) error {
	err := manifest.Reroute(ctx, db, rt, svc, func(c runtime.Container) bool { return c.ID != id })
	if err != nil {
		return err
	}
	return discard(ctx, rt, id)
}

// RemoveReplica retires the replica with the highest name. The container that
// has the name of the service stays.
func RemoveReplica(
	ctx context.Context, db *gorm.DB, rt runtime.Runtime, svc *models.Service, containers []runtime.Container,
) error {
	var last *runtime.Container
	for i := range containers {
		c := &containers[i]
		if c.Name != svc.Name && (last == nil || c.Name > last.Name) {
			last = c
		}
	}
	if last == nil {
		return nil
	}
	return Retire(ctx, db, rt, svc, last.ID)
}

// discard stops and removes a container. A stop that fails does not matter,
// the removal is forced.
func discard(ctx context.Context, rt runtime.Runtime, id string) error {
	_ = rt.StopContainer(ctx, id, runtime.StopOptions{})
	return rt.DeleteContainer(ctx, id, true)
}
