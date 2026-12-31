package rollout

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"

	"github.com/codifystudios/tidefly/internal/plane/infra/ingress"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/manifest"
	"github.com/codifystudios/tidefly/internal/plane/models"
)

// BlueGreen starts the next slot beside the serving one, with as many containers,
// moves the traffic once all are ready and removes the rest. Until the switch the
// old slot stays.
func BlueGreen(
	ctx context.Context, db *gorm.DB, rt runtime.Runtime, routes ingress.Adapter,
	svc *models.Service, resolved *manifest.ResolvedManifest,
) error {
	slot := "green"
	if svc.ActiveSlotName == slot {
		slot = "blue"
	}

	network, err := manifest.Network(ctx, db, rt, svc.ProjectID)
	if err != nil {
		return err
	}
	replicas, err := prepareSlot(ctx, rt, svc, resolved, slot)
	if err != nil {
		return err
	}
	names, err := slotNames(ctx, db, rt, svc, slot, replicas)
	if err != nil {
		return err
	}
	specs := make([]runtime.ContainerSpec, len(names))
	for i, name := range names {
		specs[i], err = manifest.Container(svc, resolved, name, network, rt.Type() == runtime.RuntimePodman)
		if err != nil {
			return err
		}
		specs[i].Labels[manifest.LabelSlot] = slot
	}
	if err := manifest.StartSlot(ctx, rt, specs...); err != nil {
		return fmt.Errorf("start %s slot, the old one stays: %w", slot, err)
	}

	if svc.WorkerID == "" && resolved.Expose.Domain != "" {
		route := ingress.Route{
			ServiceName: svc.Name,
			Domain:      resolved.Expose.Domain,
			Upstream:    fmt.Sprintf("%s:%d", svc.Name, resolved.Expose.Port),
			TLS:         resolved.Expose.TLS,
			WWW:         resolved.Expose.WWW,
		}
		if err := routes.UpdateRoute(ctx, route); err != nil {
			drop(ctx, rt, names)
			return fmt.Errorf("switch the route to the %s slot failed, rolled back: %w", slot, err)
		}
	}
	// Traefik finds the new slot of a worker by its ports.
	if err := manifest.SwitchSlot(ctx, db, rt, svc, slot, names...); err != nil {
		drop(ctx, rt, names)
		return fmt.Errorf("switch to the %s slot, the old one stays: %w", slot, err)
	}

	// Everything else of the service goes, also what a heal left under its plain
	// name. What cannot be removed now is stale and goes with the next round.
	if containers, err := rt.ListContainers(ctx, true); err == nil {
		for _, c := range manifest.Others(containers, svc.ID.String(), names...) {
			_ = discard(ctx, rt, c.ID)
		}
	}
	return nil
}

// prepareSlot removes what an aborted deploy left in the slot and returns how
// many containers the new one needs: as many as serve now, within the range of
// the service.
func prepareSlot(
	ctx context.Context, rt runtime.Runtime, svc *models.Service, resolved *manifest.ResolvedManifest, slot string,
) (int, error) {
	containers, err := rt.ListContainers(ctx, true)
	if err != nil {
		return 0, fmt.Errorf("list containers: %w", err)
	}
	current, stale := manifest.Slots(svc, manifest.Others(containers, svc.ID.String()))
	for _, c := range stale {
		if c.Labels[manifest.LabelSlot] != slot {
			continue
		}
		if err := discard(ctx, rt, c.ID); err != nil {
			return 0, fmt.Errorf("remove the leftover %q: %w", c.Name, err)
		}
	}
	running := 0
	for _, c := range current {
		if c.Status == runtime.StatusRunning {
			running++
		}
	}
	lowest, highest := manifest.ReplicaRange(resolved.Scaling)
	return min(max(running, lowest), highest), nil
}

// slotNames returns <service>-<slot> and, for further replicas, numbers after
// it that no other service has.
func slotNames(
	ctx context.Context, db *gorm.DB, rt runtime.Runtime, svc *models.Service, slot string, replicas int,
) ([]string, error) {
	first := svc.Name + "-" + slot
	if err := manifest.Free(ctx, db, rt, svc, first); err != nil {
		return nil, err
	}
	names := []string{first}
	for n := 2; len(names) < replicas; n++ {
		name := fmt.Sprintf("%s-%d", first, n)
		err := manifest.Free(ctx, db, rt, svc, name)
		if errors.Is(err, manifest.ErrNameRefused) {
			continue
		}
		if err != nil {
			return nil, err
		}
		names = append(names, name)
	}
	return names, nil
}

func drop(ctx context.Context, rt runtime.Runtime, names []string) {
	for _, name := range names {
		_ = rt.DeleteContainer(context.WithoutCancel(ctx), name, true)
	}
}
