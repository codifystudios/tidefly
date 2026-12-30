package jobs

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/codifystudios/tidefly/internal/plane/access"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/models"
	"github.com/codifystudios/tidefly/internal/plane/nodes"
	"github.com/codifystudios/tidefly/internal/plane/notification"
	"github.com/codifystudios/tidefly/internal/plane/platform/config"
	"github.com/codifystudios/tidefly/internal/plane/platform/eventbus"
	"github.com/codifystudios/tidefly/internal/plane/platform/logger"
	"github.com/codifystudios/tidefly/internal/plane/platform/metrics"
	"github.com/riverqueue/river"
	"gorm.io/gorm"
)

// NOTE: UpdateCheckArgs is defined in update_check_worker.go
// NOTE: fetchRemoteDigest/parseImageRef moved to internal/reconciler/digest.go

type MetricsArgs struct{}

func (MetricsArgs) Kind() string { return "system:metrics" }

type RetentionArgs struct {
	AuditRetentionDays        int `json:"audit_retention_days"`
	NotificationRetentionDays int `json:"notification_retention_days"`
}

func (RetentionArgs) Kind() string { return "system:retention" }

type RuntimeCleanupArgs struct {
	OlderThanHours    float64 `json:"older_than_hours"`
	StoppedContainers bool    `json:"stopped_containers"`
	DanglingImages    bool    `json:"dangling_images"`
	UnusedVolumes     bool    `json:"unused_volumes"`
}

func (RuntimeCleanupArgs) Kind() string { return "system:runtime_cleanup" }

type RuntimeHealthArgs struct{}

func (RuntimeHealthArgs) Kind() string { return "system:runtime_health" }

type SystemWorkers struct {
	rt       runtime.Runtime
	nodes    *nodes.Nodes
	db       *gorm.DB
	log      *logger.Logger
	cfg      config.JobsConfig
	notifSvc *notification.Service
	notifier *notification.Notifier
	metrics  *metrics.Registry
	bus      *eventbus.Bus
}

func newSystemWorkers(
	db *gorm.DB, n *nodes.Nodes, rt runtime.Runtime, log *logger.Logger, cfg config.JobsConfig,
	notifSvc *notification.Service, notifier *notification.Notifier, metricsReg *metrics.Registry,
	bus *eventbus.Bus,
) *SystemWorkers {
	return &SystemWorkers{rt: rt, nodes: n, db: db, log: log, cfg: cfg, notifSvc: notifSvc, notifier: notifier, metrics: metricsReg, bus: bus}
}

const (
	thresholdCPU  = 90.0
	thresholdMem  = 85.0
	thresholdDisk = 90.0
)

type MetricsWorker struct {
	river.WorkerDefaults[MetricsArgs]
	h *SystemWorkers
}

func (w *MetricsWorker) Work(ctx context.Context, _ *river.Job[MetricsArgs]) error {
	info, err := w.h.rt.SystemInfo(ctx)
	if err != nil {
		return fmt.Errorf("metrics: system info: %w", err)
	}
	w.h.metrics.SetSystem(info.CPUPercent, info.MemUsedMB, info.MemTotalMB, info.MemPercent, info.DiskUsedMB, info.DiskTotalMB, info.DiskPercent)
	w.h.metrics.UpdateRuntime()

	w.h.bus.Publish(eventbus.Event{
		Type:  eventbus.EventSystemMetrics,
		Topic: eventbus.TopicMetrics,
		Payload: eventbus.SystemMetricsPayload{
			CPUPercent: info.CPUPercent,
			MemPercent: info.MemPercent,
			DiskUsed:   info.DiskUsedMB,
			DiskTotal:  info.DiskTotalMB,
		},
	})

	w.h.metrics.IncJob(MetricsArgs{}.Kind())
	if w.h.notifSvc == nil {
		return nil
	}
	if info.CPUPercent >= thresholdCPU {
		_ = w.h.notifSvc.Upsert(ctx, "system", "system", models.SeverityWarn, fmt.Sprintf("High CPU usage: %.1f%%", info.CPUPercent))
	}
	if info.MemPercent >= thresholdMem {
		_ = w.h.notifSvc.Upsert(ctx, "system", "system", models.SeverityWarn, fmt.Sprintf("High memory usage: %.1f%% (%.0f / %.0f MB)", info.MemPercent, float64(info.MemUsedMB), float64(info.MemTotalMB)))
	}
	if info.DiskPercent >= thresholdDisk {
		_ = w.h.notifSvc.Upsert(ctx, "system", "system", models.SeverityWarn, fmt.Sprintf("High disk usage: %.1f%% (%.0f / %.0f GB)", info.DiskPercent, float64(info.DiskUsedMB)/1024, float64(info.DiskTotalMB)/1024))
	}
	return nil
}

type RetentionWorker struct {
	river.WorkerDefaults[RetentionArgs]
	h *SystemWorkers
}

func (w *RetentionWorker) Work(ctx context.Context, job *river.Job[RetentionArgs]) error {
	p := job.Args
	if p.AuditRetentionDays <= 0 {
		p.AuditRetentionDays = 90
	}
	if p.NotificationRetentionDays <= 0 {
		p.NotificationRetentionDays = 30
	}
	infoR := w.h.db.WithContext(ctx).Where("level = 'INFO' AND created_at < ?", time.Now().AddDate(0, 0, -3)).Delete(&models.AppLog{})
	warnR := w.h.db.WithContext(ctx).Where("level = 'WARN' AND created_at < ?", time.Now().AddDate(0, 0, -7)).Delete(&models.AppLog{})
	errR := w.h.db.WithContext(ctx).Where("level = 'ERROR' AND created_at < ?", time.Now().AddDate(0, 0, -30)).Delete(&models.AppLog{})
	auditR := w.h.db.WithContext(ctx).Where("created_at < ?", time.Now().AddDate(0, 0, -p.AuditRetentionDays)).Delete(&models.AuditLog{})
	notifR := w.h.db.WithContext(ctx).Where("acknowledged_at IS NOT NULL AND acknowledged_at < ?", time.Now().AddDate(0, 0, -p.NotificationRetentionDays)).Delete(&models.Notification{})
	for _, r := range []*gorm.DB{infoR, warnR, errR, auditR, notifR} {
		if r.Error != nil {
			return fmt.Errorf("retention: %w", r.Error)
		}
	}
	w.h.log.Info("jobs", fmt.Sprintf("retention: %d INFO / %d WARN / %d ERROR / %d audit / %d notifications deleted",
		infoR.RowsAffected, warnR.RowsAffected, errR.RowsAffected, auditR.RowsAffected, notifR.RowsAffected))
	w.h.metrics.IncJob(RetentionArgs{}.Kind())
	return nil
}

type RuntimeCleanupWorker struct {
	river.WorkerDefaults[RuntimeCleanupArgs]
	h *SystemWorkers
}

func (w *RuntimeCleanupWorker) Work(ctx context.Context, job *river.Job[RuntimeCleanupArgs]) error {
	p := job.Args
	if w.h.nodes != nil {
		_, failures := w.cleanupAll(ctx, p)
		if failures > 0 {
			return fmt.Errorf("cleanup: %d runtime errors", failures)
		}
		return nil
	}
	_, err := cleanupRuntime(ctx, w.h.db, w.h.rt, p)
	return err
}

// cleanupAll runs the same cleanup on the plane and on every connected worker.
// An offline worker is skipped: its images will be cleaned on the next run.
func (w *RuntimeCleanupWorker) cleanupAll(ctx context.Context, p RuntimeCleanupArgs) (int, int) {
	var workers []models.WorkerNode
	if err := w.h.db.WithContext(ctx).
		Where("status = ?", models.WorkerStatusConnected).
		Find(&workers).Error; err != nil {
		w.h.log.Info("jobs", fmt.Sprintf("runtime cleanup: list workers: %v", err))
		return 0, 1
	}
	removed, failures := 0, 0
	for _, id := range append([]string{""}, workerIDs(workers)...) {
		rt, err := w.h.nodes.Runtime(ctx, id)
		if err != nil {
			if errors.Is(err, nodes.ErrOffline) || errors.Is(err, nodes.ErrGone) {
				continue
			}
			failures++
			continue
		}
		n, err := cleanupRuntime(ctx, w.h.db, rt, p)
		removed += n
		if err != nil {
			failures++
		}
	}
	w.h.log.Info("jobs", fmt.Sprintf("runtime cleanup: removed %d resources across %d runtimes, %d errors", removed, len(workers)+1, failures))
	return removed, failures
}

func workerIDs(workers []models.WorkerNode) []string {
	ids := make([]string, 0, len(workers))
	for _, w := range workers {
		ids = append(ids, w.ID)
	}
	return ids
}

func cleanupRuntime(ctx context.Context, db *gorm.DB, rt runtime.Runtime, p RuntimeCleanupArgs) (int, error) {
	allContainers, err := rt.ListContainers(ctx, true)
	if err != nil {
		return 0, fmt.Errorf("cleanup: list containers: %w", err)
	}
	usedImages := make(map[string]string)
	usedVolumes := make(map[string]string)
	for _, c := range allContainers {
		usedImages[c.Image] = c.Name
		if details, err := rt.GetContainer(ctx, c.ID); err == nil {
			for _, m := range details.Mounts {
				if m.Volume != "" {
					usedVolumes[m.Volume] = c.Name
				}
			}
		}
	}
	cutoff := time.Now().Add(-time.Duration(p.OlderThanHours * float64(time.Hour)))
	var removed, errors int
	if p.StoppedContainers {
		for _, c := range allContainers {
			if !runtime.Prunable(c, cutoff) {
				continue
			}
			if err := rt.DeleteContainer(ctx, c.ID, false); err != nil {
				errors++
				continue
			}
			removed++
		}
	}
	if p.DanglingImages {
		images, err := rt.ListImages(ctx)
		if err != nil {
			return removed, fmt.Errorf("cleanup: list images: %w", err)
		}
		for _, img := range images {
			if len(img.Tags) > 0 || img.Created.After(cutoff) {
				continue
			}
			if _, inUse := usedImages[img.ID]; inUse {
				continue
			}
			if err := rt.DeleteImage(ctx, img.ID, false); err != nil {
				errors++
				continue
			}
			removed++
		}
	}
	if p.UnusedVolumes {
		volumes, err := rt.ListVolumes(ctx)
		if err != nil {
			return removed, fmt.Errorf("cleanup: list volumes: %w", err)
		}
		for _, v := range volumes {
			if !runtime.Owned(v.Labels) || v.CreatedAt.After(cutoff) {
				continue
			}
			if _, inUse := usedVolumes[v.Name]; inUse {
				continue
			}
			if err := rt.DeleteVolume(ctx, v.Name); err != nil {
				if strings.Contains(err.Error(), "volume is in use") || strings.Contains(err.Error(), "status 409") {
					continue
				}
				errors++
				continue
			}
			if err := access.NewStore(db).ReleaseVolume(ctx, v.Name); err != nil {
				errors++
			}
			removed++
		}
	}
	if errors > 0 {
		w.h.log.Info("jobs", fmt.Sprintf("runtime cleanup: %d resource errors", errors))
	}
	return removed, nil
}

type RuntimeHealthWorker struct {
	river.WorkerDefaults[RuntimeHealthArgs]
	h *SystemWorkers
}

func (w *RuntimeHealthWorker) Work(ctx context.Context, _ *river.Job[RuntimeHealthArgs]) error {
	containers, err := w.h.rt.ListContainers(ctx, true)
	if err != nil {
		return fmt.Errorf("healthcheck: list containers: %w", err)
	}
	for _, c := range containers {
		if c.Status == runtime.StatusDead {
			w.h.log.ContainerEvent("WARN", c.ID, c.Name, "container exited unexpectedly", "")
		}
	}
	return nil
}

// ── Webhook update helpers ────────────────────────────────────────────────────
