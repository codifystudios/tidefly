package reconciler

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/codifystudios/tidefly/internal/plane/manifest"
	"github.com/codifystudios/tidefly/internal/plane/models"
	"github.com/codifystudios/tidefly/internal/plane/nodes"
)

// Heal brings one service back after a container of it died, without waiting
// for the next round. It does nothing while someone else works on the service.
func (r *Reconciler) Heal(ctx context.Context, serviceID uuid.UUID) error {
	unlock, ok := r.locks.TryLock(serviceID.String())
	if !ok {
		return nil
	}
	defer unlock()

	var svc models.Service
	err := r.db.WithContext(ctx).First(&svc, "id = ?", serviceID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	switch svc.Status {
	case models.ServiceStatusDeploying, models.ServiceStatusStopped, models.ServiceStatusRestarting:
		return nil
	}
	rt, err := r.nodes.Runtime(ctx, svc.WorkerID)
	if errors.Is(err, nodes.ErrOffline) || errors.Is(err, nodes.ErrGone) {
		return nil
	}
	if err != nil {
		return err
	}
	resolved, err := r.resolve(ctx, &svc)
	if err != nil || resolved == nil {
		return err
	}
	current, err := r.serving(ctx, rt, &svc)
	if err != nil {
		return err
	}
	if manifest.Up(current, svc.Name) > 0 {
		return nil
	}
	if r.leftDown(ctx, rt, &svc, Delta{Action: ActionHeal}, 0, current) {
		return nil
	}
	return r.heal(ctx, rt, &svc, resolved)
}
