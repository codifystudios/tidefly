package jobs

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/codifystudios/tidefly/internal/plane/models"
	"github.com/codifystudios/tidefly/internal/plane/notification"
	"github.com/riverqueue/river"
	"gorm.io/gorm"
)

const buildTimeout = 15 * time.Minute

// WebhookWorker acts on a verified webhook delivery.
type WebhookWorker struct {
	river.WorkerDefaults[WebhookArgs]
	db       *gorm.DB
	redeploy func(ctx context.Context, serviceID string) error
	notify   func(ctx context.Context, wh models.Webhook)
}

// NewWebhookWorker wires the actions a webhook can trigger.
func NewWebhookWorker(
	db *gorm.DB,
	redeploy func(context.Context, string) error,
	notify func(context.Context, models.Webhook),
) *WebhookWorker {
	return &WebhookWorker{db: db, redeploy: redeploy, notify: notify}
}

// Timeout leaves room for an image build.
func (w *WebhookWorker) Timeout(*river.Job[WebhookArgs]) time.Duration { return buildTimeout }

// Work runs the trigger and records the outcome. Failures are not retried.
func (w *WebhookWorker) Work(ctx context.Context, job *river.Job[WebhookArgs]) error {
	var wh models.Webhook
	if err := w.db.WithContext(ctx).First(&wh, "id = ?", job.Args.WebhookID).Error; err != nil {
		return river.JobCancel(fmt.Errorf("load webhook %s: %w", job.Args.WebhookID, err))
	}

	start := time.Now()
	err := w.run(ctx, wh)

	status, msg := models.WebhookStatusSuccess, ""
	if err != nil {
		status, msg = models.WebhookStatusFailed, err.Error()
	}
	// the outcome has to be stored even when the job ran out of time
	db := w.db.WithContext(context.WithoutCancel(ctx))
	saved := errors.Join(
		db.Model(&models.WebhookDelivery{}).Where("id = ?", job.Args.DeliveryID).Updates(map[string]any{
			"status": status, "error_msg": msg, "duration": time.Since(start).Milliseconds(),
		}).Error,
		db.Model(&wh).Updates(map[string]any{"last_status": status, "last_error": msg}).Error,
	)
	if err != nil {
		return river.JobCancel(errors.Join(err, saved))
	}
	return saved
}

func (w *WebhookWorker) run(ctx context.Context, wh models.Webhook) error {
	switch wh.TriggerType {
	case models.WebhookTriggerRedeploy:
		if wh.ServiceID == nil || *wh.ServiceID == "" {
			return errors.New("webhook has no service")
		}
		var svc models.Service
		err := w.db.WithContext(ctx).
			First(&svc, "id = ? AND project_id = ?", *wh.ServiceID, wh.ProjectID).Error
		if err != nil {
			return fmt.Errorf("service %s of this project: %w", *wh.ServiceID, err)
		}
		if svc.WorkerID != "" {
			return errors.New("redeploy of services on workers is not supported yet")
		}
		if err := w.redeploy(ctx, svc.ID.String()); err != nil {
			return fmt.Errorf("redeploy %s: %w", svc.Name, err)
		}
		return nil
	case models.WebhookTriggerUpdateNotify:
		w.notify(ctx, wh)
		return nil
	default:
		return fmt.Errorf("trigger %q is not supported", wh.TriggerType)
	}
}

func (h *ServiceWorkers) redeploy(ctx context.Context, serviceID string) error {
	job := &river.Job[RedeployArgs]{Args: RedeployArgs{ServiceID: serviceID}}
	return (&RedeployWorker{h: h}).Work(ctx, job)
}

func (h *ServiceWorkers) notifyUpdate(ctx context.Context, wh models.Webhook) {
	if h.notifier == nil {
		return
	}
	h.notifier.Send(ctx, notification.Event{
		Title:   "New push: " + wh.Name,
		Message: fmt.Sprintf("webhook %q received a push", wh.Name),
		Level:   "info",
	})
}
