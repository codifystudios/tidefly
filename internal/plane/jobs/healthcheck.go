package jobs

import (
	"context"
	"fmt"
	"strings"

	"github.com/riverqueue/river"
	"gorm.io/gorm"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/manifest"
	"github.com/codifystudios/tidefly/internal/plane/models"
)

// HealthCheckWorker keeps the status of services true. It leaves containers
// alone: the reconciler heals them.
type HealthCheckWorker struct {
	river.WorkerDefaults[HealthCheckArgs]
	h *ServiceWorkers
}

func (w *HealthCheckWorker) Work(ctx context.Context, _ *river.Job[HealthCheckArgs]) error {
	offline, err := CheckServices(ctx, w.h.db, w.h.nodes.Local())
	if err != nil {
		return err
	}
	for _, svc := range offline {
		if err := w.checkOnWorker(ctx, &svc); err != nil {
			w.h.log.Warn("jobs", fmt.Sprintf("service %q: %v", svc.Name, err))
		}
	}
	return nil
}

func (w *HealthCheckWorker) checkOnWorker(ctx context.Context, svc *models.Service) error {
	rt, err := w.h.nodes.Runtime(ctx, svc.WorkerID)
	if err != nil {
		return err
	}
	containers, err := rt.ListContainers(ctx, true)
	if err != nil {
		return fmt.Errorf("list containers: %w", err)
	}
	return markUp(ctx, w.h.db, svc, containers)
}

// markUp records that a service runs again. The error stays: it may tell of an
// update that failed.
func markUp(ctx context.Context, db *gorm.DB, svc *models.Service, containers []runtime.Container) error {
	// One that gave up stays failed, even if other replicas still run.
	if svc.Status == models.ServiceStatusRunning || manifest.Up(containers, svc.Name) == 0 ||
		strings.HasPrefix(svc.LastError, manifest.ErrGaveUp.Error()) {
		return nil
	}
	return db.WithContext(ctx).Model(&models.Service{}).
		Where("id = ? AND status = ?", svc.ID, svc.Status).
		Update("status", models.ServiceStatusRunning).Error
}

// CheckServices fails the deploys that are stuck and marks services with a
// running container as running. It returns the services on workers, whose
// containers it cannot see.
func CheckServices(ctx context.Context, db *gorm.DB, rt runtime.Runtime) ([]models.Service, error) {
	var services []models.Service
	if err := db.WithContext(ctx).Where("manifest_service = ? AND status <> ?", true, models.ServiceStatusStopped).
		Find(&services).Error; err != nil {
		return nil, fmt.Errorf("list manifest: %w", err)
	}
	containers, err := rt.ListContainers(ctx, true)
	if err != nil {
		return nil, fmt.Errorf("list containers: %w", err)
	}
	var remote []models.Service
	for i := range services {
		svc := &services[i]
		switch {
		case svc.Status == models.ServiceStatusDeploying:
			err = ExpireDeploy(ctx, db, svc)
		case svc.Status == models.ServiceStatusRestarting:
			err = expireRestart(ctx, db, svc)
		case svc.ManifestJSON == "": // never deployed
		case svc.WorkerID != "":
			remote = append(remote, *svc)
		default:
			err = markUp(ctx, db, svc, containers)
		}
		if err != nil {
			return remote, fmt.Errorf("check %q: %w", svc.Name, err)
		}
	}
	return remote, nil
}
