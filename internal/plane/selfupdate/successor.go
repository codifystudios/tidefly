package selfupdate

import (
	"context"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/network"
	"github.com/moby/moby/client"
)

type endpoint struct {
	network string
	aliases []string
}

// successor is the setup of the container that replaces old. What old only got
// from its image is left out, so that the new image decides it.
func successor(
	ctx context.Context, cli *client.Client, old container.InspectResponse, image string,
) (*container.Config, []endpoint, error) {
	if _, err := cli.ImageInspect(ctx, image); err != nil {
		return nil, nil, fmt.Errorf("image %q: %w", image, err)
	}
	before, err := cli.ImageInspect(ctx, old.Image)
	if err != nil {
		return nil, nil, fmt.Errorf("image of %q: %w", old.Name, err)
	}
	config := *old.Config
	config.Image = image
	// The ID as hostname is the one the runtime gave. A shared one cannot be set.
	if strings.HasPrefix(old.ID, config.Hostname) || old.HostConfig.UTSMode.IsHost() ||
		old.HostConfig.NetworkMode.IsHost() {
		config.Hostname, config.Domainname = "", ""
	}
	// Podman reports a size for a shared memory it then refuses to size.
	if old.HostConfig.IpcMode.IsHost() {
		old.HostConfig.ShmSize = 0
	}
	// Reported by Podman and refused with cgroups v2. Tidefly sets none.
	old.HostConfig.MemorySwappiness = nil
	if was := before.Config; was != nil {
		config.Env = slices.DeleteFunc(slices.Clone(config.Env), func(v string) bool {
			return slices.Contains(was.Env, v)
		})
		config.Labels = maps.Clone(config.Labels)
		maps.DeleteFunc(config.Labels, func(k, v string) bool { return was.Labels[k] == v })
		if slices.Equal(config.Cmd, was.Cmd) {
			config.Cmd = nil
		}
		if slices.Equal(config.Entrypoint, was.Entrypoint) {
			config.Entrypoint = nil
		}
		if reflect.DeepEqual(config.Healthcheck, was.Healthcheck) {
			config.Healthcheck = nil
		}
		if config.WorkingDir == was.WorkingDir {
			config.WorkingDir = ""
		}
		if config.User == was.User {
			config.User = ""
		}
	}

	var networks []endpoint
	for name, e := range old.NetworkSettings.Networks {
		networks = append(networks, endpoint{network: name, aliases: slices.DeleteFunc(
			slices.Clone(e.Aliases), func(a string) bool { return strings.HasPrefix(old.ID, a) })})
	}
	slices.SortFunc(networks, func(a, b endpoint) int { return strings.Compare(a.network, b.network) })
	return &config, networks, nil
}

// A container can only be created on one network, older runtimes say.
func first(host *container.HostConfig, networks []endpoint) *network.NetworkingConfig {
	if !host.NetworkMode.IsUserDefined() && host.NetworkMode != "bridge" || len(networks) == 0 {
		return nil
	}
	return &network.NetworkingConfig{EndpointsConfig: map[string]*network.EndpointSettings{
		networks[0].network: {Aliases: networks[0].aliases},
	}}
}

func join(
	ctx context.Context, cli *client.Client, id string, host *container.HostConfig, networks []endpoint,
) error {
	if first(host, networks) == nil {
		return nil
	}
	for _, n := range networks[1:] {
		if _, err := cli.NetworkConnect(ctx, n.network, client.NetworkConnectOptions{
			Container: id, EndpointConfig: &network.EndpointSettings{Aliases: n.aliases},
		}); err != nil {
			return fmt.Errorf("join network %q: %w", n.network, err)
		}
	}
	return nil
}
