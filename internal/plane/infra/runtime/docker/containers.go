package docker

import (
	"context"
	"fmt"
	"io"
	"net/netip"
	"strconv"
	"time"

	"github.com/moby/moby/api/types/container"
	dockermount "github.com/moby/moby/api/types/mount"
	dockernetwork "github.com/moby/moby/api/types/network"
	"github.com/moby/moby/client"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
)

func (d *Runtime) ListContainers(ctx context.Context, all bool) ([]runtime.Container, error) {
	list, err := d.client.ContainerList(ctx, client.ContainerListOptions{All: all})
	if err != nil {
		return nil, fmt.Errorf("docker list containers: %w", err)
	}
	result := make([]runtime.Container, 0, len(list.Items))
	for _, c := range list.Items {
		if c.Labels[runtime.LabelInternal] == runtime.LabelTrue {
			continue
		}
		name := ""
		if len(c.Names) > 0 {
			name = c.Names[0][1:]
		}
		ports := make([]runtime.Port, 0, len(c.Ports))
		for _, p := range c.Ports {
			ports = append(
				ports, runtime.Port{
					HostIP:        address(p.IP),
					HostPort:      p.PublicPort,
					ContainerPort: p.PrivatePort,
					Protocol:      p.Type,
				},
			)
		}
		mounts := make([]runtime.Mount, 0, len(c.Mounts))
		for _, m := range c.Mounts {
			mounts = append(
				mounts, runtime.Mount{
					Volume:      m.Name,
					Source:      m.Name,
					Destination: m.Destination,
					Mode:        m.Mode,
					RW:          m.RW,
				},
			)
		}
		networks := make([]string, 0, len(c.NetworkSettings.Networks))
		for n := range c.NetworkSettings.Networks {
			networks = append(networks, n)
		}
		result = append(
			result, runtime.Container{
				ID:       c.ID[:12],
				Name:     name,
				Image:    c.Image,
				Status:   mapStatus(string(c.State)),
				State:    string(c.State),
				Created:  time.Unix(c.Created, 0),
				Ports:    ports,
				Labels:   c.Labels,
				Mounts:   mounts,
				Networks: networks,
			},
		)
	}
	return result, nil
}

func (d *Runtime) GetContainer(ctx context.Context, id string) (*runtime.ContainerDetails, error) {
	found, err := d.client.ContainerInspect(ctx, id, client.ContainerInspectOptions{})
	if err != nil {
		return nil, fmt.Errorf("docker inspect container: %w", err)
	}
	inspect := found.Container
	created, _ := time.Parse(time.RFC3339Nano, inspect.Created)
	name := inspect.Name
	if len(name) > 0 && name[0] == '/' {
		name = name[1:]
	}
	ports := make([]runtime.Port, 0)
	for containerPort, bindings := range inspect.NetworkSettings.Ports {
		for _, b := range bindings {
			p, err := strconv.ParseUint(b.HostPort, 10, 16)
			if err != nil {
				continue
			}
			ports = append(
				ports, runtime.Port{
					HostIP:        address(b.HostIP),
					HostPort:      uint16(p),
					ContainerPort: containerPort.Num(),
					Protocol:      string(containerPort.Proto()),
				},
			)
		}
	}
	mounts := make([]runtime.Mount, len(inspect.Mounts))
	for i, m := range inspect.Mounts {
		mounts[i] = runtime.Mount{Volume: m.Name, Source: m.Source, Destination: m.Destination, Mode: m.Mode, RW: m.RW}
	}
	networks := make([]string, 0, len(inspect.NetworkSettings.Networks))
	for n := range inspect.NetworkSettings.Networks {
		networks = append(networks, n)
	}
	health := ""
	if inspect.State.Health != nil {
		health = string(inspect.State.Health.Status)
	}
	return &runtime.ContainerDetails{
		Health:   health,
		ExitCode: inspect.State.ExitCode,
		Restarts: inspect.RestartCount,
		Container: runtime.Container{
			ID:      inspect.ID[:12],
			Name:    name,
			Image:   inspect.Config.Image,
			Status:  mapStatus(string(inspect.State.Status)),
			State:   string(inspect.State.Status),
			Created: created,
			Ports:   ports,
			Labels:  inspect.Config.Labels,
		},
		Command:       inspect.Path,
		Entrypoint:    inspect.Config.Entrypoint,
		Env:           inspect.Config.Env,
		Mounts:        mounts,
		Networks:      networks,
		RestartPolicy: string(inspect.HostConfig.RestartPolicy.Name),
	}, nil
}

// PullImage fetches the image unless it is there already.
func (d *Runtime) PullImage(ctx context.Context, ref string) error {
	if _, err := d.client.ImageInspect(ctx, ref); err == nil {
		return nil
	}
	return d.RefreshImage(ctx, ref)
}

// RefreshImage asks the registry even if the image is there.
func (d *Runtime) RefreshImage(ctx context.Context, ref string) error {
	reader, err := d.client.ImagePull(ctx, ref, client.ImagePullOptions{})
	if err != nil {
		return fmt.Errorf("docker pull image %q: %w", ref, err)
	}
	defer func() { _ = reader.Close() }()
	// Errors after the start of a pull only show in its output.
	if err := streamError(reader); err != nil {
		return fmt.Errorf("docker pull image %q: %w", ref, err)
	}
	return nil
}

// CreateContainer creates and immediately starts a container from a ContainerSpec.
func (d *Runtime) CreateContainer(ctx context.Context, spec runtime.ContainerSpec) error {
	if err := d.PullImage(ctx, spec.Image); err != nil {
		return err
	}

	if err := runtime.MakeRoom(ctx, d, spec); err != nil {
		return err
	}

	// Port bindings
	portBindings := dockernetwork.PortMap{}
	exposedPorts := dockernetwork.PortSet{}
	for _, p := range spec.Ports {
		proto := p.Protocol
		if proto == "" {
			proto = "tcp"
		}
		cp, err := dockernetwork.ParsePort(fmt.Sprintf("%d/%s", p.ContainerPort, proto))
		if err != nil {
			return fmt.Errorf("container port: %w", err)
		}
		host := netip.IPv4Unspecified()
		switch {
		case p.Loopback:
			host = netip.AddrFrom4([4]byte{127, 0, 0, 1})
		case p.IPv6:
			// No address stands for all of them, as `80:80` does.
			host = netip.Addr{}
		}
		portBindings[cp] = []dockernetwork.PortBinding{{HostIP: host, HostPort: p.HostPort}}
		exposedPorts[cp] = struct{}{}
	}

	// Volume mounts
	mounts := make([]dockermount.Mount, 0, len(spec.Volumes))
	for _, v := range spec.Volumes {
		mounts = append(
			mounts, dockermount.Mount{
				Type:     dockermount.TypeVolume,
				Source:   v.Name,
				Target:   v.Mount,
				ReadOnly: v.ReadOnly,
			},
		)
	}

	// Healthcheck
	var hc *container.HealthConfig
	if spec.Healthcheck != nil {
		hc = &container.HealthConfig{
			Test:        spec.Healthcheck.Test,
			Interval:    spec.Healthcheck.Interval,
			Timeout:     spec.Healthcheck.Timeout,
			Retries:     spec.Healthcheck.Retries,
			StartPeriod: spec.Healthcheck.StartPeriod,
		}
	}

	// Restart policy
	restart := spec.Restart
	if restart == "" {
		restart = "unless-stopped"
	}

	// Optional shell command
	var cmd []string
	if spec.Command != "" {
		cmd = []string{"sh", "-c", spec.Command}
	}
	if len(spec.Args) > 0 {
		cmd = spec.Args
	}

	cpus, shares, err := d.fitCPUs(ctx, spec.Resources)
	if err != nil {
		return err
	}

	resp, err := d.client.ContainerCreate(ctx, client.ContainerCreateOptions{
		Name: spec.Name,
		Config: &container.Config{
			Image:        spec.Image,
			Env:          spec.Env,
			Labels:       spec.Labels,
			ExposedPorts: exposedPorts,
			Healthcheck:  hc,
			Cmd:          cmd,
		},
		HostConfig: &container.HostConfig{
			Resources: container.Resources{
				Memory:            spec.Resources.Memory,
				MemoryReservation: spec.Resources.MemoryReservation,
				NanoCPUs:          int64(cpus * 1e9),
				CPUShares:         shares,
			},
			PortBindings: portBindings,
			Mounts:       mounts,
			RestartPolicy: container.RestartPolicy{
				Name: container.RestartPolicyMode(restart), MaximumRetryCount: spec.MaxRestarts,
			},
			NetworkMode: container.NetworkMode(spec.Network),
		},
		NetworkingConfig: &dockernetwork.NetworkingConfig{
			EndpointsConfig: map[string]*dockernetwork.EndpointSettings{
				spec.Network: {Aliases: aliases(spec.Alias)},
			},
		},
	})
	if err != nil {
		return fmt.Errorf("docker create container %q: %w", spec.Name, err)
	}

	started := false
	defer func() {
		// A container that did not come up would be in the way of the next try.
		if !started {
			_, _ = d.client.ContainerRemove(context.WithoutCancel(ctx), resp.ID, client.ContainerRemoveOptions{Force: true})
		}
	}()

	// A name that several networks know is looked up in the one with the highest
	// priority first (Docker 28). The stack comes before project and proxy.
	if spec.Link != nil {
		if err := d.JoinNetwork(ctx, resp.ID, *spec.Link, 1); err != nil {
			return err
		}
	}
	if spec.Expose != nil {
		if err := d.JoinNetwork(ctx, resp.ID, *spec.Expose, 0); err != nil {
			return err
		}
	}

	if _, err := d.client.ContainerStart(ctx, resp.ID, client.ContainerStartOptions{}); err != nil {
		return fmt.Errorf("docker start container %q: %w", spec.Name, err)
	}
	started = true
	return nil
}

func (d *Runtime) StartContainer(ctx context.Context, id string) error {
	_, err := d.client.ContainerStart(ctx, id, client.ContainerStartOptions{})
	return err
}

func (d *Runtime) StopContainer(ctx context.Context, id string, opts runtime.StopOptions) error {
	_, err := d.client.ContainerStop(ctx, id, client.ContainerStopOptions{Timeout: opts.Timeout})
	return err
}

func (d *Runtime) RestartContainer(ctx context.Context, id string, opts runtime.StopOptions) error {
	_, err := d.client.ContainerRestart(ctx, id, client.ContainerRestartOptions{Timeout: opts.Timeout})
	return err
}

func (d *Runtime) DeleteContainer(ctx context.Context, id string, force bool) error {
	// A forced removal reports no stop, only the death of what still ran.
	if force {
		found, err := d.client.ContainerInspect(ctx, id, client.ContainerInspectOptions{})
		if in := found.Container; err == nil && in.State != nil && in.State.Running {
			d.asked.Mark(in.ID)
		}
	}
	_, err := d.client.ContainerRemove(ctx, id, client.ContainerRemoveOptions{Force: force})
	return err
}

func (d *Runtime) ContainerLogs(ctx context.Context, id string, opts runtime.LogOptions) (io.ReadCloser, error) {
	return d.client.ContainerLogs(
		ctx, id, client.ContainerLogsOptions{
			ShowStdout: true, ShowStderr: true,
			Follow: opts.Follow, Tail: opts.Tail, Since: opts.Since, Timestamps: opts.Timestamps,
		},
	)
}

// RenameContainer renames a container by ID or name.
func (d *Runtime) RenameContainer(ctx context.Context, id, newName string) error {
	if _, err := d.client.ContainerRename(ctx, id, client.ContainerRenameOptions{NewName: newName}); err != nil {
		return fmt.Errorf("docker rename container %q → %q: %w", id, newName, err)
	}
	return nil
}
