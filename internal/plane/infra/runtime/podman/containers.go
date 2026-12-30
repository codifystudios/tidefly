package podman

import (
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/codifystudios/podkit/api/types/container"
	"github.com/codifystudios/podkit/errdefs"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
)

func shortID(id string) string {
	id = strings.TrimPrefix(id, "sha256:")
	if len(id) > 12 {
		return id[:12]
	}
	return id
}

func (p *Runtime) ListContainers(ctx context.Context, all bool) ([]runtime.Container, error) {
	list, err := p.c.ContainerList(ctx, container.ListOptions{All: all})
	if err != nil {
		return nil, fmt.Errorf("podman list containers: %w", err)
	}
	result := make([]runtime.Container, 0, len(list))
	for _, c := range list {
		if c.Labels[runtime.LabelInternal] == runtime.LabelTrue {
			continue
		}
		out := fromSummary(c)
		out.ID = shortID(c.ID)
		result = append(result, out)
	}
	return result, nil
}

// ListAllContainers returns every container on the host, including those
// marked internal, with full IDs. Used for port-conflict detection.
func (p *Runtime) ListAllContainers(ctx context.Context) ([]runtime.Container, error) {
	list, err := p.c.ContainerList(ctx, container.ListOptions{All: true})
	if err != nil {
		return nil, fmt.Errorf("podman list all containers: %w", err)
	}
	result := make([]runtime.Container, 0, len(list))
	for _, c := range list {
		result = append(result, fromSummary(c))
	}
	return result, nil
}

func fromSummary(c container.Summary) runtime.Container {
	name := ""
	if len(c.Names) > 0 {
		name = strings.TrimPrefix(c.Names[0], "/")
	}
	labels := c.Labels
	if labels == nil {
		labels = map[string]string{}
	}
	var ports []runtime.Port
	for _, pm := range c.Ports {
		ports = append(ports, runtime.Port{
			HostIP: pm.HostIP, HostPort: pm.HostPort, ContainerPort: pm.ContainerPort, Protocol: pm.Protocol,
		})
	}
	return runtime.Container{
		ID:       c.ID,
		Name:     name,
		Image:    c.Image,
		Status:   runtime.MapStatus(c.State),
		State:    c.State,
		Created:  c.Created.Time,
		Ports:    ports,
		Labels:   labels,
		Networks: c.Networks,
	}
}

func (p *Runtime) inspect(ctx context.Context, id string) (container.Inspect, error) {
	in, err := p.c.ContainerInspect(ctx, id, container.InspectOptions{})
	if err != nil {
		return in, fmt.Errorf("podman inspect container %q: %w", id, err)
	}
	return in, nil
}

func (p *Runtime) GetContainer(ctx context.Context, id string) (*runtime.ContainerDetails, error) {
	in, err := p.inspect(ctx, id)
	if err != nil {
		return nil, err
	}
	d := &runtime.ContainerDetails{
		Container: runtime.Container{
			ID:      shortID(in.ID),
			Name:    strings.TrimPrefix(in.Name, "/"),
			Image:   in.ImageName,
			Created: in.Created.Time,
			Labels:  map[string]string{},
		},
		Command: in.Path,
	}
	if s := in.State; s != nil {
		d.Status, d.State, d.ExitCode = runtime.MapStatus(s.Status), s.Status, int(s.ExitCode)
		if s.Health != nil {
			d.Health = s.Health.Status
		}
	}
	if c := in.Config; c != nil {
		if c.Labels != nil {
			d.Labels = c.Labels
		}
		d.Env, d.Entrypoint = c.Env, c.Entrypoint
	}
	if h := in.HostConfig; h != nil {
		d.RestartPolicy = h.RestartPolicy.Name
		d.Restarts = int(in.RestartCount)
	}
	for _, m := range in.Mounts {
		d.Mounts = append(d.Mounts, runtime.Mount{
			Volume: m.Name, Source: m.Source, Destination: m.Destination, Mode: m.Mode, RW: m.RW,
		})
	}
	d.Container.Mounts = d.Mounts
	if n := in.NetworkSettings; n != nil {
		for name := range n.Networks {
			d.Networks = append(d.Networks, name)
		}
		for containerPort, bindings := range n.Ports {
			port, proto, ok := strings.Cut(containerPort, "/")
			if !ok {
				proto = "tcp"
			}
			cp, _ := strconv.ParseUint(port, 10, 16)
			for _, b := range bindings {
				hp, _ := strconv.ParseUint(b.HostPort, 10, 16)
				d.Ports = append(d.Ports, runtime.Port{
					HostIP: b.HostIP, HostPort: uint16(hp), ContainerPort: uint16(cp), Protocol: proto,
				})
			}
		}
	}
	return d, nil
}

func (p *Runtime) StartContainer(ctx context.Context, id string) error {
	// A running container answers "not modified".
	if err := p.c.ContainerStart(ctx, id); err != nil && !errdefs.IsNotModified(err) {
		return fmt.Errorf("podman start %q: %w", id, err)
	}
	return nil
}

// expectEnd notes that the container is about to be ended on request. One that
// does not run has no end to come.
func (p *Runtime) expectEnd(ctx context.Context, ref string) {
	if in, err := p.inspect(ctx, ref); err == nil && in.State != nil && in.State.Running {
		p.asked.Mark(in.ID)
	}
}

func timeout(seconds *int) *uint {
	if seconds == nil || *seconds < 0 {
		return nil
	}
	return new(uint(*seconds))
}

func (p *Runtime) StopContainer(ctx context.Context, id string, opts runtime.StopOptions) error {
	p.expectEnd(ctx, id)
	err := p.c.ContainerStop(ctx, id, container.StopOptions{Timeout: timeout(opts.Timeout)})
	if err != nil && !errdefs.IsNotModified(err) {
		return fmt.Errorf("podman stop %q: %w", id, err)
	}
	return nil
}

func (p *Runtime) RestartContainer(ctx context.Context, id string, opts runtime.StopOptions) error {
	p.expectEnd(ctx, id)
	if err := p.c.ContainerRestart(ctx, id, container.RestartOptions{Timeout: timeout(opts.Timeout)}); err != nil {
		return fmt.Errorf("podman restart %q: %w", id, err)
	}
	return nil
}

func (p *Runtime) DeleteContainer(ctx context.Context, id string, force bool) error {
	p.expectEnd(ctx, id)
	if _, err := p.c.ContainerRemove(ctx, id, container.RemoveOptions{Force: force}); err != nil {
		return fmt.Errorf("podman delete %q: %w", id, err)
	}
	return nil
}

func (p *Runtime) ContainerLogs(ctx context.Context, id string, opts runtime.LogOptions) (io.ReadCloser, error) {
	rc, err := p.c.ContainerLogs(ctx, id, container.LogsOptions{
		Follow: opts.Follow, Stdout: true, Stderr: true,
		Timestamps: opts.Timestamps, Tail: opts.Tail, Since: opts.Since,
	})
	if err != nil {
		return nil, fmt.Errorf("podman logs %q: %w", id, err)
	}
	return rc, nil
}

func (p *Runtime) ContainerStats(ctx context.Context, id string) (runtime.Stats, error) {
	// The first report is the average since the start, the second one the load now.
	stream, err := p.c.ContainerStats(ctx, container.StatsOptions{Containers: []string{id}, Stream: true, Interval: 1})
	if err != nil {
		return runtime.Stats{}, fmt.Errorf("podman stats %q: %w", id, err)
	}
	defer func() { _ = stream.Close() }()
	var report container.StatsReport
	for range 2 {
		if report, err = stream.Next(); err != nil {
			return runtime.Stats{}, fmt.Errorf("podman stats %q: %w", id, err)
		}
		// A stopped container has no report, which must not count as no load.
		if len(report.Stats) == 0 || report.Stats[0].PIDs == 0 {
			return runtime.Stats{}, fmt.Errorf("podman stats %q: no usable stats", id)
		}
	}
	s := report.Stats[0]
	out := runtime.Stats{
		CPUPercent: s.CPU, MemPercent: s.MemPerc, MemUsage: s.MemUsage, MemLimit: s.MemLimit,
		BlockRead: s.BlockInput, BlockWrite: s.BlockOutput, PIDs: s.PIDs,
	}
	for _, n := range s.Network {
		out.NetworkRx += n.RxBytes
		out.NetworkTx += n.TxBytes
	}
	return out, nil
}
