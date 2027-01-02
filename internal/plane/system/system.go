package system

import (
	"context"
	"fmt"
	"sort"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/middleware"
	"github.com/codifystudios/tidefly/internal/plane/models"
	"github.com/codifystudios/tidefly/internal/plane/platform/version"
	"golang.org/x/sync/errgroup"
)

type HealthInput struct{}
type HealthOutput struct {
	Body struct {
		Status  string `json:"status"`
		Version string `json:"version"`
	}
}

type InfoInput struct{}
type InfoOutput struct {
	Body struct {
		runtime.SystemInfo
		TideflyVersion string `json:"tidefly_version"`
		BaseDomain     string `json:"base_domain" doc:"Domain under which services get names, empty without a proxy."`
	}
}

type UsedPortEntry struct {
	Port          int    `json:"port"`
	HostIP        string `json:"host_ip"`
	ContainerID   string `json:"container_id"`
	ContainerName string `json:"container_name"`
	Protocol      string `json:"protocol"`
}

type UsedPortsInput struct{}
type UsedPortsOutput struct {
	Body struct {
		Ports []UsedPortEntry `json:"ports"`
	}
}

func (h *Handler) health(_ context.Context, _ *HealthInput) (*HealthOutput, error) {
	out := &HealthOutput{}
	out.Body.Status = "ok"
	out.Body.Version = version.Version
	return out, nil
}

func (h *Handler) info(ctx context.Context, _ *InfoInput) (*InfoOutput, error) {
	info, err := h.runtime.SystemInfo(ctx)
	if err != nil {
		return nil, fmt.Errorf("system info: %w", err)
	}
	// The server counts every container on it, the dashboard only its own.
	containers, err := h.runtime.ListContainers(ctx, true)
	if err != nil {
		return nil, fmt.Errorf("list containers: %w", err)
	}
	info.ContainerCount, info.RunningCount = 0, 0
	for _, c := range containers {
		if !runtime.Owned(c.Labels) {
			continue
		}
		info.ContainerCount++
		if c.Status == runtime.StatusRunning {
			info.RunningCount++
		}
	}
	out := &InfoOutput{}
	out.Body.SystemInfo = info
	out.Body.TideflyVersion = version.Version
	out.Body.BaseDomain = h.domain(ctx)
	return out, nil
}

func (h *Handler) usedPorts(ctx context.Context, _ *UsedPortsInput) (*UsedPortsOutput, error) {
	allContainers, err := h.runtime.ListAllContainers(ctx)
	if err != nil {
		return nil, fmt.Errorf("list containers: %w", err)
	}
	type inspectResult struct{ details *runtime.ContainerDetails }
	results := make([]inspectResult, len(allContainers))
	eg, egCtx := errgroup.WithContext(ctx)
	for i, ct := range allContainers {
		i, ct := i, ct
		eg.Go(func() error {
			d, err := h.runtime.GetContainer(egCtx, ct.Name)
			if err != nil {
				d, err = h.runtime.GetContainer(egCtx, ct.ID)
				if err != nil {
					return nil
				}
			}
			results[i] = inspectResult{details: d}
			return nil
		})
	}
	if err := eg.Wait(); err != nil {
		return nil, fmt.Errorf("inspect containers: %w", err)
	}
	var entries []UsedPortEntry
	seen := make(map[int]bool)
	for _, r := range results {
		if r.details == nil {
			continue
		}
		for _, p := range r.details.Ports {
			if p.HostPort == 0 || seen[int(p.HostPort)] {
				continue
			}
			seen[int(p.HostPort)] = true
			entries = append(entries, UsedPortEntry{
				Port: int(p.HostPort), HostIP: p.HostIP,
				ContainerID: r.details.ID, ContainerName: r.details.Name,
				Protocol: p.Protocol,
			})
		}
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Port < entries[j].Port })
	// Members need the taken ports, not who holds them, and nobody learns
	// that of a container Tidefly did not deploy.
	u := middleware.UserFromHumaCtx(ctx)
	admin := u != nil && u.Role == string(models.RoleAdmin)
	owned := map[string]bool{}
	for _, c := range allContainers {
		owned[c.Name] = runtime.Owned(c.Labels)
	}
	for i := range entries {
		if !admin || !owned[entries[i].ContainerName] {
			entries[i].ContainerID, entries[i].ContainerName = "", ""
		}
	}
	out := &UsedPortsOutput{}
	out.Body.Ports = entries
	return out, nil
}
