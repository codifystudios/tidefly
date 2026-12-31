package jobs

import (
	"context"
	"fmt"
	"time"

	"github.com/riverqueue/river"

	"github.com/codifystudios/tidefly/internal/plane/models"
	"github.com/codifystudios/tidefly/internal/plane/notification"
)

type HealWorker struct {
	river.WorkerDefaults[HealArgs]
	h *ServiceWorkers
}

func (w *HealWorker) Work(ctx context.Context, job *river.Job[HealArgs]) error {
	p := job.Args
	var svc models.Service
	if err := w.h.db.Where("name = ? AND manifest_service = ? AND worker_id = ?", p.ServiceName, true, p.WorkerID).First(&svc).Error; err != nil {
		return nil
	}
	w.h.log.Info("jobs", fmt.Sprintf("self-heal: triggered for %q (reason=%s)", p.ServiceName, p.Reason))

	if svc.ManifestJSON == "" ||
		svc.Status == models.ServiceStatusDeploying ||
		svc.Status == models.ServiceStatusStopped ||
		svc.Status == models.ServiceStatusRestarting {
		w.h.log.Info("jobs", fmt.Sprintf("self-heal: skipping %q (status=%s)", p.ServiceName, svc.Status))
		return nil
	}

	if err := w.h.reconciler.Heal(ctx, svc.ID); err != nil {
		w.h.notifyHealFailed(ctx, svc.Name, err)
		return fmt.Errorf("self-heal %q: %w", p.ServiceName, err)
	}
	return nil
}

func (h *ServiceWorkers) notifyHealFailed(ctx context.Context, serviceName string, err error) {
	if h.notifier == nil {
		return
	}
	msg := fmt.Sprintf("self-heal FAILED for %q: %s — manual intervention required", serviceName, err.Error())
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		h.notifier.Send(ctx, notification.Event{Title: fmt.Sprintf("[ERROR] %s is down", serviceName), Message: msg, Level: "error"})
	}()
}
