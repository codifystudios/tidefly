package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/riverqueue/river"

	"github.com/codifystudios/tidefly/internal/plane/manifest"
	"github.com/codifystudios/tidefly/internal/plane/models"
	"github.com/codifystudios/tidefly/internal/plane/platform/eventbus"
)

// errStale cancels a second attempt: a later change may have run by now.
var errStale = errors.New("not repeated, so that it cannot undo a later change")

type UpdateWorker struct {
	river.WorkerDefaults[UpdateArgs]
	h *ServiceWorkers
}

// Timeout leaves room for an image pull and the start of the new container.
func (w *UpdateWorker) Timeout(*river.Job[UpdateArgs]) time.Duration { return buildTimeout }

func (w *UpdateWorker) Work(ctx context.Context, job *river.Job[UpdateArgs]) error {
	if job.Attempt > 1 {
		return river.JobCancel(errStale)
	}
	p := job.Args
	defer w.h.locks.Lock(p.ServiceID)()

	svc, err := w.h.service(p.ServiceID)
	if err != nil {
		return err
	}
	if err := Supersede(ctx, w.h.db, job.ID, &p); err != nil {
		return err
	}
	if svc.ManifestJSON == "" {
		return fmt.Errorf("no manifest for service %q", svc.Name)
	}
	var raw manifest.ServiceManifest
	if err := json.Unmarshal([]byte(svc.ManifestJSON), &raw); err != nil {
		return fmt.Errorf("unmarshal manifest: %w", err)
	}
	oldDomain := raw.Spec.Expose.Host()

	// needsContainer is set by what a running container cannot take over.
	changed, needsContainer := false, false
	// A service that is built names no image, so its own tag is no new one.
	built := raw.Spec.Container.Build != nil && p.Image == manifest.BuildTag(raw.Metadata.Name)
	if p.Image != "" && p.Image != raw.Spec.Container.Image && !built {
		raw.Spec.Container.Image, raw.Spec.Container.Build = p.Image, nil
		changed, needsContainer = true, true
	}
	if p.Env != nil && !slices.Equal(p.Env, raw.Spec.Container.Env) {
		raw.Spec.Container.Env = p.Env
		changed, needsContainer = true, true
	}
	if p.Replicas > 0 {
		if raw.Spec.Scaling == nil {
			raw.Spec.Scaling = &manifest.ScalingSpec{}
		}
		// The reconciler starts and stops the replicas.
		if raw.Spec.Scaling.Replicas != p.Replicas {
			raw.Spec.Scaling.Replicas, changed = p.Replicas, true
		}
	}
	// Last, so that nothing can fail between the claim and the rollout.
	if p.Domain != "" && !strings.EqualFold(p.Domain, oldDomain) {
		exposed := raw.Spec.Expose != nil
		if err := w.claimDomain(ctx, &svc, &raw, p.Domain); err != nil {
			w.h.markFailed(&svc, err)
			return cancelRefusal(err)
		}
		// An exposed service joins the proxy network, which takes a new container.
		changed, needsContainer = true, needsContainer || !exposed
	}
	if !changed {
		return nil
	}

	// A service that still waits for its dependencies gets the change when the
	// reconciler starts it.
	if strings.HasPrefix(svc.LastError, manifest.ErrDependency.Error()) {
		needsContainer = false
	}
	if needsContainer {
		if err := w.apply(ctx, &svc, &raw); err != nil {
			w.h.releaseDomain(ctx, svc.ID, oldDomain)
			w.h.markFailed(&svc, err)
			return cancelRefusal(err)
		}
	}
	return w.save(ctx, &svc, &raw, needsContainer)
}

// claimDomain exposes the service under domain, if it may have it.
func (w *UpdateWorker) claimDomain(
	ctx context.Context, svc *models.Service, raw *manifest.ServiceManifest, domain string,
) error {
	// An exposed service joins the proxy network, where some names are reserved.
	rt, err := w.h.runtimeOf(ctx, svc)
	if err != nil {
		return err
	}
	if err := manifest.CheckName(ctx, w.h.db, rt, svc, true); err != nil {
		return err
	}
	if err := manifest.CheckKeys(ctx, w.h.db, raw.Spec.Link, true); err != nil {
		return err
	}
	if err := manifest.ClaimDomain(ctx, w.h.db, svc.ID, domain); err != nil {
		return err
	}
	if raw.Spec.Expose == nil {
		raw.Spec.Expose = &manifest.ExposeSpec{TLS: true}
		if resolved, err := manifest.Resolve(raw); err == nil {
			raw.Spec.Expose.Port = resolved.Expose.Port
		}
	}
	raw.Spec.Expose.Domain = domain
	return nil
}

// apply rolls the changed manifest out.
func (w *UpdateWorker) apply(ctx context.Context, svc *models.Service, raw *manifest.ServiceManifest) error {
	resolved, err := manifest.Resolve(raw)
	if err != nil {
		return fmt.Errorf("resolve: %w", err)
	}
	// Keeps the reconciler away while both versions run.
	if err := w.h.db.Model(svc).Update("status", models.ServiceStatusDeploying).Error; err != nil {
		return fmt.Errorf("mark deploying: %w", err)
	}
	return w.h.rollOut(ctx, svc, resolved)
}

// save records the change. Status and error stay unless something was rolled out.
func (w *UpdateWorker) save(
	ctx context.Context, svc *models.Service, raw *manifest.ServiceManifest, rolledOut bool,
) error {
	updated, err := json.Marshal(raw)
	if err != nil {
		return err
	}
	updates := map[string]any{colManifest: string(updated), colPublicURL: raw.Spec.Expose.URL()}
	if rolledOut {
		updates["status"], updates[colLastError] = models.ServiceStatusRunning, ""
	}
	if err := w.h.db.Model(svc).Updates(updates).Error; err != nil {
		return fmt.Errorf("save update: %w", err)
	}
	w.h.releaseDomain(ctx, svc.ID, raw.Spec.Expose.Host())

	if w.h.bus != nil {
		w.h.bus.Publish(eventbus.Event{
			Type:    eventbus.EventServiceUpdated,
			Topic:   eventbus.TopicServices,
			Payload: eventbus.ServicePayload{ID: svc.ID.String(), Name: svc.Name},
		})
	}
	return nil
}
