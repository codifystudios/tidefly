package jobs_test

import (
	"context"
	"errors"
	"testing"

	"github.com/codifystudios/tidefly/internal/plane/jobs"
	"github.com/codifystudios/tidefly/internal/plane/models"
	"github.com/google/uuid"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"
)

func TestWebhookWorker(t *testing.T) {
	db := open(t)
	own, other := project(t, db), project(t, db)

	tests := []struct {
		name    string
		trigger models.WebhookTriggerType
		owner   string
		deploy  error
		calls   int
		want    models.WebhookStatus
	}{
		{"redeploys", models.WebhookTriggerRedeploy, own, nil, 1, models.WebhookStatusSuccess},
		{"reports failure", models.WebhookTriggerRedeploy, own, errors.New("boom"), 1, models.WebhookStatusFailed},
		{"other project", models.WebhookTriggerRedeploy, other, nil, 0, models.WebhookStatusFailed},
		{"unsupported", models.WebhookTriggerDeploy, own, nil, 0, models.WebhookStatusFailed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := models.Service{ID: uuid.New(), Name: uuid.NewString(), ProjectID: tt.owner}
			create(t, db, &svc)
			id := svc.ID.String()
			wh := models.Webhook{
				ID: uuid.NewString(), ProjectID: own, CreatedBy: "u", Name: "w", Secret: "s",
				TriggerType: tt.trigger, ServiceID: &id,
			}
			create(t, db, &wh)
			delivery := models.WebhookDelivery{ID: uuid.NewString(), WebhookID: wh.ID}
			create(t, db, &delivery)

			calls := 0
			w := jobs.NewWebhookWorker(db,
				func(context.Context, *rivertype.JobRow, string) error { calls++; return tt.deploy },
				func(context.Context, models.Webhook) {},
			)
			err := w.Work(context.Background(), &river.Job[jobs.WebhookArgs]{
				Args: jobs.WebhookArgs{WebhookID: wh.ID, DeliveryID: delivery.ID},
			})
			if (err != nil) != (tt.want == models.WebhookStatusFailed) {
				t.Errorf("Work() error = %v", err)
			}
			if calls != tt.calls {
				t.Errorf("redeploy calls = %d, want %d", calls, tt.calls)
			}
			if err := db.First(&delivery, "id = ?", delivery.ID).Error; err != nil {
				t.Fatal(err)
			}
			if delivery.Status != tt.want {
				t.Errorf("status = %q (%s), want %q", delivery.Status, delivery.ErrorMsg, tt.want)
			}
		})
	}
}
