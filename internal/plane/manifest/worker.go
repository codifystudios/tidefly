package manifest

import (
	"context"
	"fmt"
	"slices"
	"time"

	"gorm.io/gorm"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/models"
)

// routeSettle is how long Traefik takes to follow, it asks every few seconds.
const routeSettle = 10 * time.Second

// publishOnWorker makes a container reachable for Traefik, which runs on the
// plane and gets to a worker through a port of its host.
func publishOnWorker(spec *runtime.ContainerSpec, r *ResolvedManifest) {
	spec.Expose = nil
	if r.Exposed && r.Expose.Port > 0 {
		spec.Ports = []runtime.PortBinding{
			// Without a host port the runtime picks a free one.
			{ContainerPort: r.Expose.Port, Protocol: "tcp", Loopback: true},
		}
	}
}

// SavePorts records on which ports of its worker the running containers of a
// service answer. Services on the plane need none.
func SavePorts(ctx context.Context, db *gorm.DB, svc *models.Service, containers []runtime.Container) error {
	if svc.WorkerID == "" {
		return nil
	}
	var ports []int32
	current, _ := Slots(svc, containers)
	for _, c := range current {
		if c.Labels[runtime.LabelServiceID] != svc.ID.String() || c.Status != runtime.StatusRunning {
			continue
		}
		for _, p := range c.Ports {
			if p.HostPort > 0 {
				ports = append(ports, int32(p.HostPort))
			}
		}
	}
	slices.Sort(ports)
	ports = slices.Compact(ports)
	if slices.Equal(ports, svc.WorkerPorts) {
		return nil
	}
	svc.WorkerPorts = ports
	// The update time tells how long a deploy has been running.
	if err := db.WithContext(ctx).Model(&models.Service{}).Where("id = ?", svc.ID).
		Select("WorkerPorts").UpdateColumns(&models.Service{WorkerPorts: ports}).Error; err != nil {
		return fmt.Errorf("save ports of %q: %w", svc.Name, err)
	}
	return nil
}

// RefreshPorts records the ports after containers came or went.
func RefreshPorts(ctx context.Context, db *gorm.DB, rt runtime.Runtime, svc *models.Service) error {
	if svc.WorkerID == "" {
		return nil
	}
	containers, err := rt.ListContainers(ctx, true)
	if err != nil {
		return fmt.Errorf("list containers: %w", err)
	}
	return SavePorts(ctx, db, svc, containers)
}

// Reroute moves the traffic of a service on a worker to the containers that
// stay, before the others are removed. On the plane DNS does that by itself.
func Reroute(
	ctx context.Context, db *gorm.DB, rt runtime.Runtime, svc *models.Service, stays func(runtime.Container) bool,
) error {
	if svc.WorkerID == "" {
		return nil
	}
	containers, err := rt.ListContainers(ctx, true)
	if err != nil {
		return fmt.Errorf("list containers: %w", err)
	}
	before := svc.WorkerPorts
	if err := SavePorts(ctx, db, svc, slices.DeleteFunc(containers, func(c runtime.Container) bool {
		return !stays(c)
	})); err != nil {
		return err
	}
	if !slices.Equal(before, svc.WorkerPorts) {
		// The new ports are saved: a canceled wait undoes nothing.
		select {
		case <-ctx.Done():
		case <-time.After(routeSettle):
		}
	}
	return nil
}
