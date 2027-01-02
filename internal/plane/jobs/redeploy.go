package jobs

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/riverqueue/river"

	"github.com/codifystudios/tidefly/internal/plane/manifest"
	"github.com/codifystudios/tidefly/internal/plane/models"
	"github.com/codifystudios/tidefly/internal/plane/platform/eventbus"
)

type RedeployWorker struct {
	river.WorkerDefaults[RedeployArgs]
	h *ServiceWorkers
}

// Timeout leaves room for an image build.
func (w *RedeployWorker) Timeout(*river.Job[RedeployArgs]) time.Duration { return buildTimeout }

func (w *RedeployWorker) Work(ctx context.Context, job *river.Job[RedeployArgs]) error {
	p := job.Args
	// An image asked for must not come back after a later one.
	if p.ImageOverride != "" && job.Attempt > 1 {
		return river.JobCancel(errStale)
	}
	defer w.h.locks.Lock(p.ServiceID)()

	svc, err := w.h.service(p.ServiceID)
	if err != nil {
		return err
	}
	asked := UpdateArgs{ServiceID: p.ServiceID, Image: p.ImageOverride}
	if err := Supersede(ctx, w.h.db, job.ID, &asked); err != nil {
		return err
	}
	p.ImageOverride = asked.Image
	if svc.ManifestJSON == "" {
		err := fmt.Errorf("service %q was never deployed; delete it and create it again", svc.Name)
		w.h.markFailed(&svc, err)
		return river.JobCancel(err)
	}
	w.h.db.Model(&svc).Update("status", models.ServiceStatusDeploying)

	var raw manifest.ServiceManifest
	if err := json.Unmarshal([]byte(svc.ManifestJSON), &raw); err != nil {
		w.h.markFailed(&svc, err)
		return fmt.Errorf("unmarshal manifest: %w", err)
	}
	if p.ImageOverride != "" {
		raw.Spec.Container.Image = p.ImageOverride
		raw.Spec.Container.Build = nil
	}

	resolved, err := manifest.Resolve(&raw)
	if err != nil {
		w.h.markFailed(&svc, err)
		return fmt.Errorf("resolve: %w", err)
	}

	if resolved.Build == nil && p.ImageOverride == "" {
		if src, ok := GitSource(raw.Metadata.Labels, resolved.Container.Image); ok {
			resolved.Build = src
		}
	}

	// The tag may stand for a newer image by now. A heal keeps the local one.
	if resolved.Build == nil {
		if err := w.h.refresh(ctx, &svc, resolved.Container.Image); err != nil {
			w.h.markFailed(&svc, err)
			return err
		}
	}

	if err := w.h.rollOut(ctx, &svc, resolved); err != nil {
		w.h.markFailed(&svc, err)
		return cancelRefusal(err)
	}
	w.finish(&svc, &raw, resolved.Scaling.Strategy)
	return nil
}

// finish records a successful redeploy and announces it.
func (w *RedeployWorker) finish(svc *models.Service, raw *manifest.ServiceManifest, strategy string) {
	updated, _ := json.Marshal(raw)
	w.h.db.Model(svc).Updates(map[string]any{
		"status":     models.ServiceStatusRunning,
		colPublicURL: raw.Spec.Expose.URL(),
		colManifest:  string(updated),
		colLastError: "",
	})

	id := svc.ID.String()
	if w.h.bus != nil {
		w.h.bus.Publish(eventbus.Event{
			Type:      eventbus.EventDeployDone,
			Topic:     eventbus.TopicDeploy,
			ProjectID: svc.ProjectID,
			Payload:   eventbus.DeployDonePayload{DeployID: id, ServiceID: id},
		})
		w.h.bus.Publish(eventbus.Event{
			Type:      eventbus.EventServiceUpdated,
			Topic:     eventbus.TopicServices,
			ProjectID: svc.ProjectID,
			Payload:   eventbus.ServicePayload{ID: id, Name: svc.Name, ProjectID: svc.ProjectID},
		})
	}
	w.h.log.Info("jobs", fmt.Sprintf("service redeploy complete: %s (strategy=%s)", svc.Name, strategy))
}
