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
	UnusedImages      bool    `json:"unused_images"`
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
	cleanupRuntimeTimeout = 2 * time.Minute
	cleanupJobTimeout     = 30 * time.Minute
)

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
	h        *SystemWorkers
	runtimes map[string]runtime.Runtime
}

func (w *RuntimeCleanupWorker) Timeout(*river.Job[RuntimeCleanupArgs]) time.Duration {
	return cleanupJobTimeout
}

func (w *RuntimeCleanupWorker) Work(ctx context.Context, job *river.Job[RuntimeCleanupArgs]) error {
	w.cleanupAll(ctx, job.Args)
	return nil
}

// cleanupAll runs the same cleanup on the plane and on every connected worker.
// An offline worker is skipped: its images will be cleaned on the next run.
func (w *RuntimeCleanupWorker) cleanupAll(ctx context.Context, p RuntimeCleanupArgs) {
	var workers []models.WorkerNode
	if err := w.h.db.WithContext(ctx).
		Where("status = ?", models.WorkerStatusConnected).
		Find(&workers).Error; err != nil {
		w.h.log.Info("jobs", fmt.Sprintf("runtime cleanup: list workers: %v", err))
		return
	}
	removed, resourceErrors, cleaned, failures := 0, 0, 0, 0
	for _, id := range append([]string{""}, targetIDs(workers)...) {
		rt, err := w.runtimeFor(ctx, id)
		if err != nil {
			if errors.Is(err, nodes.ErrOffline) || errors.Is(err, nodes.ErrGone) {
				continue
			}
			w.h.log.Info("jobs", fmt.Sprintf("runtime cleanup on %s: %v", runtimeLabel(id), err))
			failures++
			continue
		}
		runCtx, cancel := context.WithTimeout(ctx, cleanupRuntimeTimeout)
		n, errs, err := cleanupRuntime(runCtx, w.h.db, rt, p, id)
		cancel()
		removed += n
		resourceErrors += errs
		cleaned++
		if err != nil {
			w.h.log.Info("jobs", fmt.Sprintf("runtime cleanup on %s: %v", runtimeLabel(id), err))
			failures++
		}
	}
	w.h.log.Info("jobs", fmt.Sprintf("runtime cleanup: removed %d resources across %d runtimes, %d errors", removed, cleaned, resourceErrors+failures))
}

func (w *RuntimeCleanupWorker) runtimeFor(ctx context.Context, id string) (runtime.Runtime, error) {
	if w.runtimes != nil {
		if rt, ok := w.runtimes[id]; ok {
			return rt, nil
		}
		return nil, nodes.ErrOffline
	}
	return w.h.nodes.Runtime(ctx, id)
}

func targetIDs(workers []models.WorkerNode) []string {
	ids := make([]string, 0, len(workers))
	for _, w := range workers {
		ids = append(ids, w.ID)
	}
	return ids
}

func cleanupRuntime(ctx context.Context, db *gorm.DB, rt runtime.Runtime, p RuntimeCleanupArgs, workerID string) (int, int, error) {
	allContainers, err := rt.ListContainers(ctx, true)
	if err != nil {
		return 0, 0, fmt.Errorf("cleanup: list containers: %w", err)
	}
	usedVolumes := make(map[string]string)
	for _, c := range allContainers {
		if details, err := rt.GetContainer(ctx, c.ID); err == nil {
			for _, m := range details.Mounts {
				if m.Volume != "" {
					usedVolumes[m.Volume] = c.Name
				}
			}
		}
	}
	cutoff := time.Now().Add(-time.Duration(p.OlderThanHours * float64(time.Hour)))
	var removed, errCount int
	var failed error
	if p.UnusedImages {
		n, err := removeUnusedImages(ctx, db, rt, workerID, cutoff)
		removed += n
		if err != nil {
			failed = fmt.Errorf("cleanup: unused images: %w", err)
		}
	}
	if p.StoppedContainers {
		for _, c := range allContainers {
			if !runtime.Prunable(c, cutoff) {
				continue
			}
			if err := rt.DeleteContainer(ctx, c.ID, false); err != nil {
				errCount++
				continue
			}
			removed++
		}
	}
	if p.DanglingImages {
		n, err := rt.PruneImages(ctx, cutoff)
		removed += n
		if err != nil {
			// Reported after the volumes are cleaned.
			failed = errors.Join(failed, fmt.Errorf("cleanup: prune images: %w", err))
		}
	}
	if p.UnusedVolumes {
		volumes, err := rt.ListVolumes(ctx)
		if err != nil {
			return removed, errCount, fmt.Errorf("cleanup: list volumes: %w", err)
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
				errCount++
				continue
			}
			if ownedHere(ctx, db, v.Name, workerID) {
				if err := access.NewStore(db).ReleaseVolume(ctx, v.Name); err != nil {
					errCount++
				}
			}
			removed++
		}
	}
	return removed, errCount, failed
}

type RuntimeHealthWorker struct {
	river.WorkerDefaults[RuntimeHealthArgs]
	h *SystemWorkers
}

func (w *RuntimeHealthWorker) Work(ctx context.Context, _ *river.Job[RuntimeHealthArgs]) error {
	containers, _, err := w.h.nodes.Containers(ctx, true)
	if err != nil {
		return fmt.Errorf("healthcheck: list containers: %w", err)
	}
	for _, c := range containers {
		if c.Status == runtime.StatusDead {
			name := c.Name
			if c.WorkerName != "" {
				name += " on " + c.WorkerName
			}
			w.h.log.ContainerEvent("WARN", c.ID, name, "container exited unexpectedly", "")
		}
	}
	return nil
}

// ── Webhook update helpers ────────────────────────────────────────────────────

// ownedHere reports whether a recorded volume owner belongs to a project on the
// server being cleaned. When that cannot be told, keep the record.
func ownedHere(ctx context.Context, db *gorm.DB, name, workerID string) bool {
	var owner models.VolumeOwner
	if err := db.WithContext(ctx).First(&owner, "name = ?", name).Error; err != nil {
		return false
	}
	if owner.ProjectID == "" {
		return workerID == ""
	}
	var project models.Project
	if err := db.WithContext(ctx).First(&project, "id = ?", owner.ProjectID).Error; err != nil {
		// A deleted project owns nothing. Any other failure keeps the record.
		return errors.Is(err, gorm.ErrRecordNotFound)
	}
	if project.WorkerID == nil {
		return false
	}
	return *project.WorkerID == workerID
}

// NewRuntimeCleanupWorker builds the cleanup worker. runtimes optionally
// overrides the runtimes of the plane ("") and workers, for tests.
func NewRuntimeCleanupWorker(db *gorm.DB, n *nodes.Nodes, log *logger.Logger, runtimes map[string]runtime.Runtime) *RuntimeCleanupWorker {
	return &RuntimeCleanupWorker{runtimes: runtimes, h: &SystemWorkers{db: db, nodes: n, log: log}}
}

func runtimeLabel(workerID string) string {
	if workerID == "" {
		return "plane"
	}
	return "worker " + workerID
}
