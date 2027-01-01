package container

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/manifest"
	"github.com/codifystudios/tidefly/internal/plane/models"
	"github.com/codifystudios/tidefly/internal/plane/platform/logger"
)

type getResourcesInput struct {
	ID     string `path:"id"`
	Worker string `query:"worker" doc:"ID of the worker the container is on, empty for the plane"`
}

type getResourcesOutput struct {
	Body *runtime.ResourceConfig
}

type containerAutoscalingConfig struct {
	Enabled bool    `json:"enabled"`
	Min     int     `json:"min" minimum:"1"`
	Max     int     `json:"max" minimum:"1"`
	Metric  string  `json:"metric" enum:"cpu,memory,requests"`
	Target  float64 `json:"target" minimum:"1" maximum:"100"`
}

type updateResourcesInput struct {
	ID     string `path:"id"`
	Worker string `query:"worker" doc:"ID of the worker the container is on, empty for the plane"`
	Body   struct {
		CPUCores       float64                     `json:"cpu_cores" minimum:"0"`
		MemoryMB       int64                       `json:"memory_mb" minimum:"0"`
		MemorySwapMB   int64                       `json:"memory_swap_mb" minimum:"-1"`
		RestartPolicy  string                      `json:"restart_policy,omitempty" enum:"no,always,on-failure,unless-stopped"`
		MaxRetries     int                         `json:"max_retries" minimum:"0"`
		Replicas       int                         `json:"replicas,omitempty" minimum:"1"`
		DeployStrategy string                      `json:"deploy_strategy,omitempty" enum:"rolling,recreate,blue-green"`
		Autoscaling    *containerAutoscalingConfig `json:"autoscaling,omitempty"`
	}
}

type updateResourcesOutput struct {
	Body struct {
		RestartRequired bool     `json:"restart_required"`
		Applied         []string `json:"applied"`
		Message         string   `json:"message"`
	}
}

func (h *Handler) getResources(ctx context.Context, input *getResourcesInput) (*getResourcesOutput, error) {
	t, err := h.authorize(ctx, input.Worker, input.ID)
	if err != nil {
		return nil, err
	}
	cfg, err := t.rt.GetResources(ctx, t.ID)
	if err != nil {
		return nil, fmt.Errorf("get resources: %w", err)
	}
	if serviceID := t.Labels["tidefly.service-id"]; serviceID != "" {
		var svc models.Service
		if err := h.db.WithContext(ctx).Select("manifest_json").Where("id = ?", serviceID).First(&svc).Error; err == nil && svc.ManifestJSON != "" {
			var raw manifest.ServiceManifest
			if err := json.Unmarshal([]byte(svc.ManifestJSON), &raw); err == nil && raw.Spec.Scaling != nil {
				if raw.Spec.Scaling.Strategy != "" {
					cfg.DeployStrategy = raw.Spec.Scaling.Strategy
				}
				if raw.Spec.Scaling.Replicas > 0 {
					cfg.Replicas = raw.Spec.Scaling.Replicas
				}
				if as := raw.Spec.Scaling.Autoscaling; as != nil {
					cfg.Autoscaling = &runtime.AutoscalingConfig{
						Enabled: as.Enabled, Metric: as.Metric,
						Target: float64(as.Target), Min: as.Min, Max: as.Max,
					}
				}
			}
		}
	}
	return &getResourcesOutput{Body: cfg}, nil
}

func (h *Handler) updateResources(ctx context.Context, input *updateResourcesInput) (*updateResourcesOutput, error) {
	t, err := h.authorize(ctx, input.Worker, input.ID)
	if err != nil {
		return nil, err
	}
	if input.Body.MemoryMB > 0 && input.Body.MemoryMB < 6 {
		return nil, huma422("memory_mb must be >= 6 or 0 (unlimited)")
	}
	if input.Body.MemoryMB > 0 && input.Body.MemorySwapMB > 0 && input.Body.MemorySwapMB < input.Body.MemoryMB {
		return nil, huma422(fmt.Sprintf("memory_swap_mb must be >= memory_mb (%d)", input.Body.MemoryMB))
	}
	if input.Body.MaxRetries > 0 && input.Body.RestartPolicy != "on-failure" {
		return nil, huma422("max_retries only valid with restart_policy=on-failure")
	}
	if input.Body.Autoscaling != nil && input.Body.Autoscaling.Min > input.Body.Autoscaling.Max {
		return nil, huma422("autoscaling min must be <= max")
	}
	cfg := runtime.ResourceConfig{
		CPUCores: input.Body.CPUCores, MemoryMB: input.Body.MemoryMB,
		MemorySwapMB: input.Body.MemorySwapMB, RestartPolicy: input.Body.RestartPolicy,
		MaxRetries: input.Body.MaxRetries, Replicas: input.Body.Replicas,
		DeployStrategy: input.Body.DeployStrategy,
	}
	if input.Body.Autoscaling != nil {
		cfg.Autoscaling = &runtime.AutoscalingConfig{
			Enabled: input.Body.Autoscaling.Enabled, Min: input.Body.Autoscaling.Min,
			Max: input.Body.Autoscaling.Max, Metric: input.Body.Autoscaling.Metric,
			Target: input.Body.Autoscaling.Target,
		}
	}
	if err := h.enforceable(ctx, t, &cfg); err != nil {
		return nil, err
	}
	result, err := t.rt.UpdateResources(ctx, t.ID, cfg)
	h.log.Audit(ctx, logger.AuditEntry{
		Action:     logger.AuditContainerUpdate,
		ResourceID: t.ID,
		Success:    err == nil,
		Details: fmt.Sprintf("cpu=%.2f mem=%dMB swap=%dMB restart=%s retries=%d replicas=%d strategy=%s",
			input.Body.CPUCores, input.Body.MemoryMB, input.Body.MemorySwapMB,
			input.Body.RestartPolicy, input.Body.MaxRetries, input.Body.Replicas, input.Body.DeployStrategy),
	})
	if err != nil {
		return nil, fmt.Errorf("update resources: %w", err)
	}
	h.syncManifest(ctx, t.Labels["tidefly.service-id"], input)
	out := &updateResourcesOutput{}
	out.Body.RestartRequired = result.RestartRequired
	out.Body.Applied = result.Applied
	switch {
	case result.RestartRequired:
		out.Body.Message = "Memory limit reduced — container was restarted to apply changes"
	case len(result.Applied) == 0:
		out.Body.Message = "No changes applied"
	default:
		out.Body.Message = "Resource limits updated live"
	}
	return out, nil
}

// enforceable refuses a new limit the runtime would ignore and drops unchanged ones.
func (h *Handler) enforceable(ctx context.Context, t target, want *runtime.ResourceConfig) error {
	info, err := t.rt.SystemInfo(ctx)
	if err != nil {
		return fmt.Errorf("system info: %w", err)
	}
	if len(info.MissingLimits) == 0 {
		return nil
	}
	have, err := t.rt.GetResources(ctx, t.ID)
	if err != nil {
		return fmt.Errorf("get resources: %w", err)
	}
	if asked := runtime.Unenforceable(info.MissingLimits, *want, *have); len(asked) > 0 {
		return huma422(runtime.LimitsWarning(asked))
	}
	runtime.KeepUnenforced(info.MissingLimits, want, *have)
	return nil
}

// syncManifest keeps what was changed for the next container of the service.
func (h *Handler) syncManifest(ctx context.Context, serviceID string, input *updateResourcesInput) {
	if serviceID == "" {
		return
	}
	var svc models.Service
	if err := h.db.WithContext(ctx).Where("id = ?", serviceID).First(&svc).Error; err != nil {
		return
	}
	if svc.ManifestJSON == "" {
		return
	}
	var raw manifest.ServiceManifest
	if err := json.Unmarshal([]byte(svc.ManifestJSON), &raw); err != nil {
		return
	}
	setLimits(&raw.Spec.Container, input.Body.MemoryMB, input.Body.CPUCores)
	if raw.Spec.Scaling == nil {
		raw.Spec.Scaling = &manifest.ScalingSpec{}
	}
	if input.Body.Replicas > 0 {
		raw.Spec.Scaling.Replicas = input.Body.Replicas
	}
	if input.Body.DeployStrategy != "" {
		raw.Spec.Scaling.Strategy = input.Body.DeployStrategy
	}
	setRestart(raw.Spec.Scaling, input.Body.RestartPolicy, input.Body.MaxRetries)
	if as := input.Body.Autoscaling; as != nil {
		raw.Spec.Scaling.Autoscaling = &manifest.AutoscalingSpec{
			Enabled: as.Enabled, Metric: as.Metric, Target: int(as.Target),
			Min: as.Min, Max: as.Max,
		}
	}
	updated, err := json.Marshal(&raw)
	if err != nil {
		return
	}
	h.db.Model(&svc).Update("manifest_json", string(updated))
}

// setRestart stores a restart policy of the runtime in the words of a
// manifest; empty keeps the stored one.
func setRestart(s *manifest.ScalingSpec, policy string, retries int) {
	switch policy {
	case "":
		return
	case "no":
		s.Restart, retries = "never", 0
	case "on-failure":
		s.Restart = policy
	default:
		s.Restart, retries = "always", 0
	}
	s.MaxRestarts = retries
}

// setLimits stores the limits of a container; 0 means none.
func setLimits(c *manifest.ContainerSpec, memoryMB int64, cores float64) {
	r := manifest.ResourceSpec{}
	if c.Resources != nil {
		r = *c.Resources
	}
	r.MemoryLimit, r.CPULimit = "", ""
	if memoryMB > 0 {
		r.MemoryLimit = strconv.FormatInt(memoryMB, 10) + "Mi"
	}
	if cores > 0 {
		r.CPULimit = strconv.FormatFloat(cores, 'g', -1, 64)
	}
	c.Resources = &r
	if r == (manifest.ResourceSpec{}) {
		c.Resources = nil
	}
}
