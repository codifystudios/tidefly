package podman

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/codifystudios/podkit/api/types/container"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
)

func (p *Runtime) CreateContainer(ctx context.Context, spec runtime.ContainerSpec) error {
	img := qualifyImage(spec.Image)
	if err := p.PullImage(ctx, img); err != nil {
		return err
	}
	if err := runtime.MakeRoom(ctx, p, spec); err != nil {
		return err
	}
	for _, l := range []*runtime.NetworkLink{spec.Link, spec.Expose} {
		if l != nil {
			if err := p.CreateNetwork(ctx, l.Network); err != nil {
				return err
			}
		}
	}
	created, err := p.c.ContainerCreate(ctx, createSpec(img, spec))
	if err != nil {
		return fmt.Errorf("podman create container %q: %w", spec.Name, err)
	}
	if err := p.StartContainer(ctx, created.ID); err != nil {
		// A container that did not come up would be in the way of the next try.
		_ = p.DeleteContainer(context.WithoutCancel(ctx), created.ID, true)
		return err
	}
	return nil
}

func createSpec(img string, spec runtime.ContainerSpec) container.CreateSpec {
	out := container.CreateSpec{
		Name:           spec.Name,
		Image:          img,
		Env:            envMap(spec.Env),
		Labels:         spec.Labels,
		RestartPolicy:  spec.Restart,
		NetNS:          &container.Namespace{Mode: "bridge"},
		Networks:       map[string]container.NetworkOptions{spec.Network: aliases(spec.Alias)},
		ResourceLimits: resourceLimits(spec.Resources),
	}
	if out.RestartPolicy == "" {
		out.RestartPolicy = "unless-stopped"
	}
	if spec.MaxRestarts > 0 {
		out.RestartRetries = new(uint(spec.MaxRestarts))
	}
	for _, l := range []*runtime.NetworkLink{spec.Link, spec.Expose} {
		if l != nil {
			out.Networks[l.Network] = aliases(l.Alias)
		}
	}
	if spec.Command != "" {
		out.Command = []string{"sh", "-c", spec.Command}
	}
	if len(spec.Args) > 0 {
		out.Command = spec.Args
	}
	for _, pm := range spec.Ports {
		proto := pm.Protocol
		if proto == "" {
			proto = "tcp"
		}
		// Without a host port Podman picks a free one.
		host, _ := strconv.ParseUint(pm.HostPort, 10, 16)
		mapping := container.PortMapping{
			HostPort: uint16(host), ContainerPort: uint16(pm.ContainerPort), Protocol: proto,
		}
		if pm.Loopback {
			mapping.HostIP = "127.0.0.1"
		}
		out.PortMappings = append(out.PortMappings, mapping)
	}
	for _, v := range spec.Volumes {
		volume := container.NamedVolume{Name: v.Name, Dest: v.Mount}
		if v.ReadOnly {
			volume.Options = []string{"ro"}
		}
		out.Volumes = append(out.Volumes, volume)
	}
	if h := spec.Healthcheck; h != nil {
		out.HealthConfig = &container.HealthCheckSpec{
			Test: h.Test, Interval: int64(h.Interval), Timeout: int64(h.Timeout),
			Retries: h.Retries, StartPeriod: int64(h.StartPeriod),
		}
	}
	return out
}

func aliases(alias string) container.NetworkOptions {
	if alias == "" {
		return container.NetworkOptions{}
	}
	return container.NetworkOptions{Aliases: []string{alias}}
}

func envMap(env []string) map[string]string {
	m := make(map[string]string, len(env))
	for _, e := range env {
		if key, value, ok := strings.Cut(e, "="); ok {
			m[key] = value
		}
	}
	return m
}

// qualifyImage prepends docker.io/ to short image names, which Podman does not
// resolve without further configuration.
func qualifyImage(image string) string {
	if first, _, ok := strings.Cut(image, "/"); ok {
		if strings.ContainsAny(first, ".:") || first == "localhost" {
			return image
		}
		return "docker.io/" + image
	}
	return "docker.io/library/" + image
}
