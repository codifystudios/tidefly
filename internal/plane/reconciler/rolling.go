package reconciler

import (
	"context"
	"fmt"
	"time"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/manifest"
	"github.com/codifystudios/tidefly/internal/plane/models"
)

// rolling performs a zero-downtime rolling update:
// For each running replica: start new → wait healthy → stop old.
//
// If a new replica fails the health check, the rollout is aborted
// and old replicas keep running. The Reconciler retries on the next tick.
func (r *Reconciler) rolling(ctx context.Context, rt runtime.Runtime, svc *models.Service, resolved *manifest.ResolvedManifest) error {
	containers, err := rt.ListContainers(ctx, true)
	if err != nil {
		return fmt.Errorf("rolling: list containers: %w", err)
	}

	var current []runtime.Container
	for _, ct := range containers {
		if ct.Labels["tidefly.service"] == svc.Name {
			current = append(current, ct)
		}
	}

	desiredReplicas, _ := manifest.ReplicaRange(resolved.Scaling)

	isPodman := rt.Type() == runtime.RuntimePodman
	network, err := manifest.Network(ctx, r.db, rt, svc.ProjectID)
	if err != nil {
		return fmt.Errorf("rolling: %w", err)
	}

	// Nothing running → simple deploy
	if len(current) == 0 {
		spec, err := manifest.Container(svc, resolved, svc.Name, network, isPodman)
		if err != nil {
			return fmt.Errorf("rolling: %w", err)
		}
		return rt.CreateContainer(ctx, spec)
	}

	// Roll each replica one by one
	for i, old := range current {
		newName := fmt.Sprintf("%s-roll-%d-%d", svc.Name, time.Now().Unix(), i)

		spec, err := manifest.Container(svc, resolved, newName, network, isPodman)
		if err != nil {
			return fmt.Errorf("rolling: %w", err)
		}
		spec.Labels["tidefly.rolling-index"] = fmt.Sprintf("%d", i)

		r.log.Info("reconciler", fmt.Sprintf("rolling: %q replica %d/%d starting (%s)", svc.Name, i+1, len(current), newName))

		if err := rt.CreateContainer(ctx, spec); err != nil {
			return fmt.Errorf("rolling: create replica %d: %w", i+1, err)
		}

		if err := waitHealthy(ctx, rt, newName, healthTimeout); err != nil {
			// Abort — remove failed new replica, keep old running
			_ = rt.StopContainer(ctx, newName, runtime.StopOptions{})
			_ = rt.DeleteContainer(ctx, newName, true)
			return fmt.Errorf("rolling: replica %d/%d unhealthy, rollout aborted (old kept): %w", i+1, len(current), err)
		}

		r.log.Info("reconciler", fmt.Sprintf("rolling: %q replica %d/%d healthy — stopping old (%s)", svc.Name, i+1, len(current), old.Name))

		// Only stop old after new is confirmed healthy
		if err := manifest.Reroute(ctx, r.db, rt, svc, func(c runtime.Container) bool { return c.ID != old.ID }); err != nil {
			return fmt.Errorf("rolling: %w", err)
		}
		// The new replica serves: an old one that stays does not fail the update.
		_ = rt.StopContainer(ctx, old.ID, runtime.StopOptions{})
		_ = rt.DeleteContainer(ctx, old.ID, true)
	}

	// Scale up to desired if needed
	for i := len(current); i < desiredReplicas; i++ {
		newName, err := manifest.NextReplica(ctx, r.db, rt, svc)
		if err != nil {
			return fmt.Errorf("rolling: %w", err)
		}
		spec, err := manifest.Container(svc, resolved, newName, network, isPodman)
		if err != nil {
			return fmt.Errorf("rolling: %w", err)
		}

		if err := rt.CreateContainer(ctx, spec); err != nil {
			r.log.Error("reconciler", fmt.Sprintf("rolling: scale-up replica %d failed", i+1), err)
		}
	}

	r.log.Info("reconciler", fmt.Sprintf("rolling: %q complete (%d replicas)", svc.Name, desiredReplicas))
	return nil
}
