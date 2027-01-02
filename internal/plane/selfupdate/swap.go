// Package selfupdate replaces the containers of Tidefly itself with newer ones.
// It speaks the Docker API, which Podman serves too.
package selfupdate

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/client"
)

const (
	// healthWait is how long a new container has to get healthy.
	healthWait = 2 * time.Minute
	// settle is how long one without healthcheck has to keep running.
	settle = 5 * time.Second
	// reviveWait is how long the old container is tried again.
	reviveWait  = time.Minute
	stopSeconds = 30
	keptSuffix  = "_old"
)

// Client returns a client for the socket of the runtime, as DOCKER_HOST names it.
func Client() (*client.Client, error) {
	return client.New(client.FromEnv)
}

// Swap replaces the container called name with one of image that is set up the
// same way. Only one of the two runs at a time. A new one that does not get
// healthy, or never passes the probe, is removed, and the old one serves again.
func Swap(ctx context.Context, cli *client.Client, name, image string, probe ...string) error {
	found, err := cli.ContainerInspect(ctx, name, client.ContainerInspectOptions{})
	if err != nil {
		return fmt.Errorf("inspect %q: %w", name, err)
	}
	old := found.Container
	config, networks, err := successor(ctx, cli, old, image)
	if err != nil {
		return err
	}
	kept := name + keptSuffix
	// Left over from an update that was cut off; the running one has the name.
	_, _ = cli.ContainerRemove(ctx, kept, client.ContainerRemoveOptions{Force: true})

	if _, err := cli.ContainerStop(ctx, old.ID, client.ContainerStopOptions{Timeout: new(stopSeconds)}); err != nil {
		// It may be down all the same.
		return errors.Join(fmt.Errorf("stop %q: %w", name, err), revive(context.WithoutCancel(ctx), cli, old.ID))
	}
	// From here on the old one has to come back, whatever happens to ctx.
	after := context.WithoutCancel(ctx)
	if _, err := cli.ContainerRename(after, old.ID, client.ContainerRenameOptions{NewName: kept}); err != nil {
		return errors.Join(fmt.Errorf("rename %q: %w", name, err), revive(after, cli, old.ID))
	}

	err = start(ctx, cli, name, config, old.HostConfig, networks, probe)
	if err == nil {
		_, _ = cli.ContainerRemove(after, old.ID, client.ContainerRemoveOptions{Force: true})
		return nil
	}
	_, removed := cli.ContainerRemove(after, name, client.ContainerRemoveOptions{Force: true})
	_, back := cli.ContainerRename(after, old.ID, client.ContainerRenameOptions{NewName: name})
	if back == nil {
		back = revive(after, cli, old.ID)
	} else {
		back = errors.Join(removed, back)
	}
	if back != nil {
		return errors.Join(err, fmt.Errorf("restore %q: %w", name, back))
	}
	return fmt.Errorf("the old %q serves again: %w", name, err)
}

// revive starts the old container again. Podman frees the ports of a container
// that failed to start only after a moment.
func revive(ctx context.Context, cli *client.Client, id string) error {
	for deadline := time.Now().Add(reviveWait); ; {
		_, err := cli.ContainerStart(ctx, id, client.ContainerStartOptions{})
		if err == nil || time.Now().After(deadline) {
			return err
		}
		time.Sleep(time.Second)
	}
}

// start creates a container on its networks and waits until it is up.
func start(
	ctx context.Context, cli *client.Client, name string,
	config *container.Config, host *container.HostConfig, networks []endpoint, probe []string,
) error {
	created, err := cli.ContainerCreate(ctx, client.ContainerCreateOptions{
		Name: name, Config: config, HostConfig: host, NetworkingConfig: first(host, networks),
	})
	if err != nil {
		return fmt.Errorf("create %q: %w", name, err)
	}
	if err := join(ctx, cli, created.ID, host, networks); err != nil {
		return err
	}
	if _, err := cli.ContainerStart(ctx, created.ID, client.ContainerStartOptions{}); err != nil {
		return fmt.Errorf("start %q: %w", name, err)
	}
	return await(ctx, cli, created.ID, probe)
}

func await(ctx context.Context, cli *client.Client, id string, probe []string) error {
	deadline := time.Now().Add(healthWait)
	var since time.Time
	for {
		found, err := cli.ContainerInspect(ctx, id, client.ContainerInspectOptions{})
		if err != nil {
			return fmt.Errorf("inspect the new container: %w", err)
		}
		state := found.Container.State
		switch {
		case !state.Running || state.Restarting:
			return fmt.Errorf("the new container stopped with exit code %d", state.ExitCode)
		case len(probe) > 0:
			if passes(ctx, cli, id, probe) {
				return nil
			}
		case state.Health != nil && state.Health.Status == container.Healthy:
			return nil
		case state.Health != nil && state.Health.Status == container.Unhealthy:
			return errors.New("the healthcheck of the new container fails")
		case state.Health != nil && state.Health.Status != container.NoHealthcheck:
		case since.IsZero():
			since = time.Now()
		case time.Since(since) >= settle:
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("the new container was not healthy within %s", healthWait)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Second):
		}
	}
}

// passes runs the command in the container and reports whether it succeeded.
func passes(ctx context.Context, cli *client.Client, id string, command []string) bool {
	created, err := cli.ExecCreate(ctx, id, client.ExecCreateOptions{AttachStdout: true, Cmd: command})
	if err != nil {
		return false
	}
	run, err := cli.ExecAttach(ctx, created.ID, client.ExecAttachOptions{})
	if err != nil {
		return false
	}
	defer run.Close()
	// The output ends with the command.
	if _, err := io.Copy(io.Discard, run.Reader); err != nil {
		return false
	}
	found, err := cli.ExecInspect(ctx, created.ID, client.ExecInspectOptions{})
	return err == nil && !found.Running && found.ExitCode == 0
}
