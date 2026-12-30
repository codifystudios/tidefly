package jobs

import (
	"context"
	"time"

	"gorm.io/gorm"

	"github.com/codifystudios/tidefly/internal/plane/models"
)

// stuckDeploy is longer than any deploy job may run.
const stuckDeploy = buildTimeout + 5*time.Minute

// expireRestart hands a service whose restart was cut off back to the health
// check and the reconciler, which see what is left of it.
func expireRestart(ctx context.Context, db *gorm.DB, svc *models.Service) error {
	if time.Since(svc.UpdatedAt) < stuckDeploy {
		return nil
	}
	return db.WithContext(ctx).Model(&models.Service{}).
		Where("id = ? AND status = ? AND updated_at = ?", svc.ID, svc.Status, svc.UpdatedAt).
		Update("status", models.ServiceStatusRunning).Error
}

// ExpireDeploy marks a deploy that will not finish any more as failed. The
// record stays: it is the user's, and it says what went wrong. A record that
// changed since it was read is left alone.
func ExpireDeploy(ctx context.Context, db *gorm.DB, svc *models.Service) error {
	if svc.Status != models.ServiceStatusDeploying || time.Since(svc.UpdatedAt) < stuckDeploy {
		return nil
	}
	return db.WithContext(ctx).Model(&models.Service{}).
		Where("id = ? AND status = ? AND updated_at = ?", svc.ID, svc.Status, svc.UpdatedAt).
		Updates(map[string]any{
			"status":     models.ServiceStatusFailed,
			colLastError: "deploy did not finish",
		}).Error
}
