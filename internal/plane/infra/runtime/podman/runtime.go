// Package podman implements the Runtime interface with the podkit SDK.
package podman

import (
	"context"
	"fmt"
	"slices"

	"github.com/codifystudios/podkit/client"
	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/host"
	"github.com/shirou/gopsutil/v4/mem"
	"gorm.io/gorm"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
)

type Runtime struct {
	c     *client.Client
	db    *gorm.DB // optional — nil for plain runtime without DB
	asked runtime.Requested
}

func New(socketPath string, db *gorm.DB) (*Runtime, error) {
	if socketPath == "" {
		socketPath = runtime.DefaultPodmanSocket()
	}
	c, err := client.New(client.WithHost("unix://"+socketPath), client.WithAPIVersionNegotiation())
	if err != nil {
		return nil, fmt.Errorf("podman client: %w", err)
	}
	return &Runtime{c: c, db: db}, nil
}

func (p *Runtime) Type() runtime.RuntimeType { return runtime.RuntimePodman }

func (p *Runtime) Ping(ctx context.Context) error {
	if _, err := p.c.Ping(ctx); err != nil {
		return fmt.Errorf("podman ping: %w", err)
	}
	return nil
}

func (p *Runtime) SystemInfo(ctx context.Context) (runtime.SystemInfo, error) {
	info, err := p.c.Info(ctx)
	if err != nil {
		return runtime.SystemInfo{}, fmt.Errorf("podman system info: %w", err)
	}
	si := runtime.SystemInfo{RuntimeType: runtime.RuntimePodman}
	if ver, err := p.c.ServerVersion(ctx); err == nil {
		si.Version, si.APIVersion, si.OS, si.Architecture = ver.Version, ver.APIVersion, ver.Os, ver.Arch
	}
	// Root can always delegate; the list only holds what is in use by now.
	si.Rootless = info.Host.Security.Rootless
	if si.Rootless {
		has := func(controller string) bool { return slices.Contains(info.Host.CgroupControllers, controller) }
		si.MissingLimits = runtime.MissingLimits(has("memory"), has("cpu"))
	}
	cs := info.Store.Containers
	si.ContainerCount, si.RunningCount = cs.Number, cs.Running
	si.PausedCount, si.StoppedCount = cs.Paused, cs.Stopped

	if pct, err := cpu.PercentWithContext(ctx, 0, false); err == nil && len(pct) > 0 {
		si.CPUPercent = pct[0]
	}
	if vm, err := mem.VirtualMemoryWithContext(ctx); err == nil {
		si.TotalMemory = int64(vm.Total)
		si.MemTotalMB, si.MemUsedMB = int64(vm.Total/1024/1024), int64(vm.Used/1024/1024)
		si.MemPercent = vm.UsedPercent
	}
	if du, err := disk.UsageWithContext(ctx, "/"); err == nil {
		si.DiskTotalMB, si.DiskUsedMB = int64(du.Total/1024/1024), int64(du.Used/1024/1024)
		si.DiskPercent = du.UsedPercent
	}
	if up, err := host.Uptime(); err == nil {
		si.UptimeSeconds = up
	}
	return si, nil
}
