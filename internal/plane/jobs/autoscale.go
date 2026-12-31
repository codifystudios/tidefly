package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"sync"
	"time"

	"github.com/riverqueue/river"
	"gorm.io/gorm"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/manifest"
	"github.com/codifystudios/tidefly/internal/plane/models"
	"github.com/codifystudios/tidefly/internal/plane/nodes"
	"github.com/codifystudios/tidefly/internal/plane/rollout"
)

// Load returns the usage that the metric of an autoscaled service stands for.
// Requests are not measured, so nothing scales by them.
func Load(metric string, cpu, memory float64) (float64, bool) {
	switch metric {
	case "cpu":
		return cpu, true
	case "memory":
		return memory, true
	}
	return 0, false
}

// Unchanged reports whether a service is still running what was read, so that a
// replica is not added beside a deploy.
func Unchanged(ctx context.Context, db *gorm.DB, svc *models.Service) (bool, error) {
	var now models.Service
	err := db.WithContext(ctx).Select("status", "manifest_json", "secret_versions").
		Where("id = ?", svc.ID).Limit(1).Find(&now).Error
	// A redeploy in between may also have changed only which secrets are current.
	return now.Status == models.ServiceStatusRunning && now.ManifestJSON == svc.ManifestJSON &&
		maps.Equal(now.SecretVersions, svc.SecretVersions), err
}

const (
	scaleUpCooldown   = 30 * time.Second
	scaleDownCooldown = 3 * time.Minute
)

type scaleEntry struct {
	lastScaleUp         time.Time
	lastScaleDown       time.Time
	belowThresholdSince time.Time
}

type scaleTracker struct {
	mu sync.Mutex
	m  map[string]scaleEntry
}

func (t *scaleTracker) get(name string) scaleEntry {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.m[name]
}

func (t *scaleTracker) set(name string, e scaleEntry) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.m[name] = e
}

type AutoscaleWorker struct {
	river.WorkerDefaults[AutoscaleArgs]
	h *ServiceWorkers
}

// Timeout leaves time to measure many containers, a second or two each.
func (w *AutoscaleWorker) Timeout(*river.Job[AutoscaleArgs]) time.Duration { return buildTimeout }

func (w *AutoscaleWorker) Work(ctx context.Context, _ *river.Job[AutoscaleArgs]) error {
	var services []models.Service
	if err := w.h.db.Where("manifest_service = ? AND status = ?", true, models.ServiceStatusRunning).
		Find(&services).Error; err != nil {
		return fmt.Errorf("autoscale: list manifest: %w", err)
	}
	for i := range services {
		if err := w.processAutoscale(ctx, &services[i]); err != nil {
			w.h.log.Warn("jobs", fmt.Sprintf("autoscale failed for %q: %v", services[i].Name, err))
		}
	}
	return nil
}

func (w *AutoscaleWorker) processAutoscale(ctx context.Context, svc *models.Service) error {
	if svc.ManifestJSON == "" {
		return nil
	}
	var raw manifest.ServiceManifest
	if err := json.Unmarshal([]byte(svc.ManifestJSON), &raw); err != nil {
		return nil
	}
	resolved, err := manifest.Resolve(&raw)
	if err != nil {
		return nil
	}
	as := resolved.Scaling.Autoscaling
	if !as.Enabled {
		return nil
	}
	// A new replica gets the values the others run with.
	if _, err := w.h.env.Fill(ctx, svc, resolved, true); err != nil {
		return err
	}

	now := time.Now()
	entry := w.h.scaleHistory.get(svc.Name)

	rt, err := w.h.runtimeOf(ctx, svc)
	if errors.Is(err, nodes.ErrOffline) || errors.Is(err, nodes.ErrGone) {
		return nil
	}
	if err != nil {
		return err
	}
	svcContainers, err := currentContainers(ctx, rt, svc)
	if err != nil {
		return err
	}
	if len(svcContainers) == 0 {
		return nil
	}

	var totalCPU, totalMem float64
	var measured int
	for _, ct := range svcContainers {
		m, err := readContainerStats(ctx, rt, ct.ID)
		if err != nil {
			continue
		}
		totalCPU += m.cpuPercent
		totalMem += m.memPercent
		measured++
	}
	if measured == 0 {
		return nil
	}

	load, ok := Load(as.Metric, totalCPU/float64(measured), totalMem/float64(measured))
	if !ok {
		return nil
	}
	target := float64(as.Target)
	current := len(svcContainers)
	// Someone else is at work: the next round measures again.
	unlock, ok := w.h.locks.TryLock(svc.ID.String())
	if !ok {
		return nil
	}
	defer unlock()
	if svcContainers, err = currentContainers(ctx, rt, svc); err != nil || len(svcContainers) != current {
		return err
	}
	// Measuring took a while.
	if same, err := Unchanged(ctx, w.h.db, svc); err != nil || !same {
		return err
	}

	switch {
	case load >= target && current < as.Max:
		if now.Sub(entry.lastScaleUp) < scaleUpCooldown {
			return nil
		}
		w.h.log.Info("jobs", fmt.Sprintf("autoscale UP: %s %d→%d", svc.Name, current, current+1))
		if err := rollout.AddReplica(ctx, w.h.db, rt, svc, resolved); err != nil {
			return err
		}
		entry.lastScaleUp = now
		entry.belowThresholdSince = time.Time{}
		w.h.scaleHistory.set(svc.Name, entry)

	case load < target*0.5 && current > as.Min:
		if entry.belowThresholdSince.IsZero() {
			entry.belowThresholdSince = now
			w.h.scaleHistory.set(svc.Name, entry)
			return nil
		}
		if now.Sub(entry.belowThresholdSince) < scaleDownCooldown {
			return nil
		}
		w.h.log.Info("jobs", fmt.Sprintf("autoscale DOWN: %s %d→%d", svc.Name, current, current-1))
		if err := rollout.RemoveReplica(ctx, w.h.db, rt, svc, svcContainers); err != nil {
			return err
		}
		entry.lastScaleDown = now
		entry.belowThresholdSince = time.Time{}
		w.h.scaleHistory.set(svc.Name, entry)

	default:
		if !entry.belowThresholdSince.IsZero() && load >= target*0.5 {
			entry.belowThresholdSince = time.Time{}
			w.h.scaleHistory.set(svc.Name, entry)
		}
	}
	return nil
}

// currentContainers returns the running containers of the serving slot: one on
// its way in or out is not scaled.
func currentContainers(ctx context.Context, rt runtime.Runtime, svc *models.Service) ([]runtime.Container, error) {
	containers, err := rt.ListContainers(ctx, false)
	if err != nil {
		return nil, err
	}
	var own []runtime.Container
	for _, ct := range containers {
		if ct.Labels["tidefly.service"] == svc.Name {
			own = append(own, ct)
		}
	}
	own, _ = manifest.Slots(svc, own)
	return own, nil
}

type containerMetrics struct {
	cpuPercent float64
	memPercent float64
}

// A read that hangs would hold up the autoscaling of all services.
func readContainerStats(ctx context.Context, rt runtime.Runtime, id string) (*containerMetrics, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	stats, err := rt.ContainerStats(ctx, id)
	if err != nil {
		return nil, err
	}
	cpu := stats.CPUPercent
	// With a limit, full load is the limit and not one core.
	limits, err := rt.GetResources(ctx, id)
	if err != nil {
		return nil, err
	}
	if limits.CPUCores > 0 {
		cpu /= limits.CPUCores
	}
	return &containerMetrics{cpuPercent: cpu, memPercent: stats.MemPercent}, nil
}
