package jobs_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/codifystudios/tidefly/internal/plane/jobs"
	"github.com/codifystudios/tidefly/internal/plane/models"
)

func TestRestartIsDueInItsMinuteOnly(t *testing.T) {
	db := open(t)
	add := func(status models.ServiceStatus) string {
		svc := models.Service{
			ID: uuid.New(), Name: uuid.NewString(), ManifestService: true, Status: status,
			ManifestJSON: `{"spec":{"maintenance":{"restartCron":"30 4 * * *"}}}`,
		}
		create(t, db, &svc)
		t.Cleanup(func() { db.Unscoped().Delete(&svc) })
		return svc.ID.String()
	}
	running := add(models.ServiceStatusRunning)
	add(models.ServiceStatusStopped)

	berlin := time.FixedZone("CET", 3600)
	for at, due := range map[time.Time]bool{
		time.Date(2027, 1, 5, 4, 30, 42, 0, time.UTC): true,
		time.Date(2027, 1, 5, 5, 30, 5, 0, berlin):    true,
		time.Date(2027, 1, 5, 4, 29, 59, 0, time.UTC): false,
		time.Date(2027, 1, 5, 4, 31, 0, 0, time.UTC):  false,
	} {
		list, err := jobs.DueRestarts(context.Background(), db, at)
		if err != nil {
			t.Fatal(err)
		}
		found := len(list) == 1 && list[0].ServiceID == running
		if found != due || (!due && len(list) != 0) {
			t.Errorf("%s: %+v", at, list)
		}
	}
}

func TestCutOffRestartIsHandedBack(t *testing.T) {
	db := open(t)
	add := func(age time.Duration) *models.Service {
		svc := &models.Service{
			ID: uuid.New(), Name: "h" + uuid.NewString(), ManifestService: true,
			Status: models.ServiceStatusRestarting, ManifestJSON: `{}`,
		}
		create(t, db, svc)
		db.Model(svc).UpdateColumn("updated_at", time.Now().Add(-age))
		t.Cleanup(func() { db.Unscoped().Delete(svc) })
		return svc
	}
	old, fresh := add(time.Hour), add(time.Minute)
	if _, err := jobs.CheckServices(context.Background(), db, listed{}); err != nil {
		t.Fatal(err)
	}
	for svc, want := range map[*models.Service]models.ServiceStatus{
		old: models.ServiceStatusRunning, fresh: models.ServiceStatusRestarting,
	} {
		var got models.Service
		db.First(&got, "id = ?", svc.ID)
		if got.Status != want {
			t.Errorf("status = %s, want %s", got.Status, want)
		}
	}
}
