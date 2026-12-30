package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
	"gorm.io/gorm"

	"github.com/codifystudios/tidefly/internal/plane/manifest"
	"github.com/codifystudios/tidefly/internal/plane/models"
	"github.com/codifystudios/tidefly/internal/plane/rollout"
)

const (
	restartTick = time.Minute
	// restartLate is how long after its time a restart still happens.
	restartLate = 10 * time.Minute
)

// RestartTickArgs looks for services whose scheduled restart is due.
type RestartTickArgs struct{}

func (RestartTickArgs) Kind() string { return "restart_tick" }

// ScheduledRestartArgs restarts a service for the time its cron named.
type ScheduledRestartArgs struct {
	ServiceID string    `json:"service_id"`
	At        time.Time `json:"at"`
}

func (ScheduledRestartArgs) Kind() string { return "scheduled_restart" }

// InsertOpts keeps one job per time. A restart that failed is not repeated.
func (ScheduledRestartArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{MaxAttempts: 1, UniqueOpts: river.UniqueOpts{ByArgs: true}}
}

type RestartTickWorker struct {
	river.WorkerDefaults[RestartTickArgs]
	h *ServiceWorkers
}

func (w *RestartTickWorker) Work(ctx context.Context, job *river.Job[RestartTickArgs]) error {
	due, err := DueRestarts(ctx, w.h.db, job.ScheduledAt)
	if err != nil {
		return err
	}
	for _, args := range due {
		if _, err := river.ClientFromContext[pgx.Tx](ctx).Insert(ctx, args, nil); err != nil {
			return fmt.Errorf("schedule restart: %w", err)
		}
	}
	return nil
}

// DueRestarts returns the restarts of running services that fall into the
// minute of now, by UTC.
func DueRestarts(ctx context.Context, db *gorm.DB, now time.Time) ([]ScheduledRestartArgs, error) {
	var services []models.Service
	err := db.WithContext(ctx).Where("manifest_service = ? AND status = ? AND manifest_json LIKE ?",
		true, models.ServiceStatusRunning, `%"restartCron"%`).Find(&services).Error
	if err != nil {
		return nil, fmt.Errorf("list services: %w", err)
	}
	at := now.UTC().Truncate(restartTick)
	var due []ScheduledRestartArgs
	for i := range services {
		var m manifest.ServiceManifest
		if json.Unmarshal([]byte(services[i].ManifestJSON), &m) != nil || m.Spec.Maintenance == nil {
			continue
		}
		schedule, err := manifest.ParseCron(m.Spec.Maintenance.RestartCron)
		if err == nil && schedule.Next(at.Add(-time.Second)).Equal(at) {
			due = append(due, ScheduledRestartArgs{ServiceID: services[i].ID.String(), At: at})
		}
	}
	return due, nil
}

type ScheduledRestartWorker struct {
	river.WorkerDefaults[ScheduledRestartArgs]
	h *ServiceWorkers
}

func (w *ScheduledRestartWorker) Timeout(*river.Job[ScheduledRestartArgs]) time.Duration {
	return buildTimeout
}

func (w *ScheduledRestartWorker) Work(ctx context.Context, job *river.Job[ScheduledRestartArgs]) error {
	if time.Since(job.Args.At) > restartLate {
		return nil
	}
	if _, err := uuid.Parse(job.Args.ServiceID); err != nil {
		return river.JobCancel(err)
	}
	defer w.h.locks.Lock(job.Args.ServiceID)()
	return w.h.ScheduledRestart(ctx, job.Args.ServiceID)
}

// ScheduledRestart restarts the containers of a running service one by one. The
// caller holds its lock.
func (h *ServiceWorkers) ScheduledRestart(ctx context.Context, id string) error {
	svc, err := h.service(id)
	if err != nil {
		return err
	}
	if svc.Status != models.ServiceStatusRunning {
		return nil
	}
	rt, err := h.runtimeOf(ctx, &svc)
	if err != nil {
		return err
	}
	containers, err := currentContainers(ctx, rt, &svc)
	if err != nil {
		return fmt.Errorf("list containers: %w", err)
	}
	// Keeps the health check from judging a container that is just restarting.
	mark := func(from, to models.ServiceStatus, reason string) error {
		return h.db.WithContext(context.WithoutCancel(ctx)).Model(&models.Service{}).
			Where("id = ? AND status = ?", svc.ID, from).
			Updates(map[string]any{"status": to, colLastError: reason}).Error
	}
	if err := mark(models.ServiceStatusRunning, models.ServiceStatusRestarting, svc.LastError); err != nil {
		return err
	}
	if err := rollout.Restart(ctx, h.db, rt, &svc, containers); err != nil {
		reason := "scheduled restart: " + err.Error()
		return errors.Join(err, mark(models.ServiceStatusRestarting, models.ServiceStatusFailed, reason))
	}
	return mark(models.ServiceStatusRestarting, models.ServiceStatusRunning, "")
}
