package jobs

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/riverqueue/river"

	"github.com/codifystudios/tidefly/internal/plane/models"
	"github.com/codifystudios/tidefly/internal/plane/nodes"
	"github.com/codifystudios/tidefly/internal/plane/platform/eventbus"
	"github.com/codifystudios/tidefly/internal/plane/rollout"
)

type DeleteWorker struct {
	river.WorkerDefaults[DeleteArgs]
	h *ServiceWorkers
}

// Timeout leaves room to wait for a deploy of the service to end.
func (w *DeleteWorker) Timeout(*river.Job[DeleteArgs]) time.Duration { return buildTimeout }

func (w *DeleteWorker) Work(ctx context.Context, job *river.Job[DeleteArgs]) error {
	defer w.h.locks.Lock(job.Args.ServiceID)()

	svc, err := w.h.service(job.Args.ServiceID)
	if err != nil {
		return err
	}

	rt, err := w.h.runtimeOf(ctx, &svc)
	if errors.Is(err, nodes.ErrGone) {
		w.h.log.Warn("jobs", fmt.Sprintf("containers of %q stay on its removed worker: %v", svc.Name, err))
		return w.forget(ctx, &svc)
	}
	if err != nil {
		return err
	}
	if err := rollout.Remove(ctx, w.h.db, rt, &svc); err != nil {
		return err
	}
	w.h.removeStackNetwork(ctx, rt, &svc)
	return w.forget(ctx, &svc)
}

// forget removes the route and the record of a deleted service.
func (w *DeleteWorker) forget(ctx context.Context, svc *models.Service) error {
	_ = w.h.ingress.RemoveRoute(ctx, svc.Name)
	if err := w.h.db.Delete(svc).Error; err != nil {
		return err
	}
	if w.h.bus != nil {
		w.h.bus.Publish(eventbus.Event{
			Type:      eventbus.EventServiceDeleted,
			Topic:     eventbus.TopicServices,
			ProjectID: svc.ProjectID,
			Payload: eventbus.ServicePayload{
				ID:        svc.ID.String(),
				Name:      svc.Name,
				ProjectID: svc.ProjectID,
			},
		})
	}
	return nil
}
