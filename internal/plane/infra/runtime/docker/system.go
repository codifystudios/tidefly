package docker

import (
	"context"
	"fmt"
	"slices"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/moby/moby/client"
	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/host"
	"github.com/shirou/gopsutil/v4/mem"
)

func (d *Runtime) Type() runtime.RuntimeType { return runtime.RuntimeDocker }

func (d *Runtime) Ping(ctx context.Context) error {
	_, err := d.client.Ping(ctx, client.PingOptions{})
	return err
}

func (d *Runtime) SystemInfo(ctx context.Context) (runtime.SystemInfo, error) {
	found, err := d.client.Info(ctx, client.InfoOptions{})
	if err != nil {
		return runtime.SystemInfo{}, fmt.Errorf("docker info: %w", err)
	}
	ver, err := d.client.ServerVersion(ctx, client.ServerVersionOptions{})
	if err != nil {
		return runtime.SystemInfo{}, fmt.Errorf("docker version: %w", err)
	}
	info := found.Info
	si := runtime.SystemInfo{
		RuntimeType:    runtime.RuntimeDocker,
		Version:        ver.Version,
		APIVersion:     ver.APIVersion,
		OS:             info.OSType,
		Architecture:   info.Architecture,
		TotalMemory:    info.MemTotal,
		ContainerCount: info.Containers,
		RunningCount:   info.ContainersRunning,
		PausedCount:    info.ContainersPaused,
		StoppedCount:   info.ContainersStopped,
		MissingLimits:  runtime.MissingLimits(info.MemoryLimit, info.CPUCfsQuota),
		Rootless:       slices.Contains(info.SecurityOptions, "name=rootless"),
	}
	if cpuPcts, err := cpu.PercentWithContext(ctx, 0, false); err == nil && len(cpuPcts) > 0 {
		si.CPUPercent = cpuPcts[0]
	}
	if vmStat, err := mem.VirtualMemoryWithContext(ctx); err == nil {
		si.MemTotalMB = int64(vmStat.Total / 1024 / 1024)
		si.MemUsedMB = int64(vmStat.Used / 1024 / 1024)
		si.MemPercent = vmStat.UsedPercent
	}
	if diskStat, err := disk.UsageWithContext(ctx, "/"); err == nil {
		si.DiskTotalMB = int64(diskStat.Total / 1024 / 1024)
		si.DiskUsedMB = int64(diskStat.Used / 1024 / 1024)
		si.DiskPercent = diskStat.UsedPercent
	}

	if uptime, err := host.Uptime(); err == nil {
		si.UptimeSeconds = uptime
	}
	return si, nil
}
