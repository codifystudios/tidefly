package webhook

import (
	"context"

	"github.com/codifystudios/tidefly/internal/plane/models"
	"github.com/danielgtaylor/huma/v2"
)

func (h *Handler) checkTrigger(ctx context.Context, input *webhookCreateInput) error {
	switch input.Body.TriggerType {
	case models.WebhookTriggerRedeploy:
		id := input.Body.ServiceID
		if id == nil || !h.store.HasService(ctx, input.PID, *id) {
			return huma.Error400BadRequest("service_id must name a service of this project")
		}
	case models.WebhookTriggerUpdateNotify:
	default:
		return huma.Error400BadRequest("trigger_type must be redeploy or update_notify")
	}
	return nil
}
