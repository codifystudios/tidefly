package selfupdate

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/mount"
	"github.com/moby/moby/client"
)

// Flag makes the plane binary finish an update instead of serving.
const Flag = "--self-update-finish"

const (
	envContainer = "TIDEFLY_UPDATER_CONTAINER"
	envImage     = "TIDEFLY_UPDATER_IMAGE"
	socket       = "/var/run/docker.sock"
)

// HandOver lets a helper container replace the container called name, which is
// the one this process runs in and therefore cannot swap itself.
func HandOver(ctx context.Context, cli *client.Client, name, image string) error {
	found, err := cli.ContainerInspect(ctx, name, client.ContainerInspectOptions{})
	if err != nil {
		return fmt.Errorf("inspect %q: %w", name, err)
	}
	self := found.Container
	// Where the socket is on the host differs: rootless, Podman.
	source := ""
	for _, m := range self.Mounts {
		if m.Destination == socket {
			source = m.Source
		}
	}
	if source == "" {
		return fmt.Errorf("%q has no socket mounted at %s", name, socket)
	}
	helper := name + "_updater"
	// The one of the last update stays until now, for its log. A running one
	// makes the create below fail.
	_, _ = cli.ContainerRemove(ctx, helper, client.ContainerRemoveOptions{})
	created, err := cli.ContainerCreate(ctx, client.ContainerCreateOptions{Name: helper, Config: &container.Config{
		Image:      image,
		Entrypoint: []string{"/app/tidefly-plane", Flag},
		Env:        []string{envContainer + "=" + name, envImage + "=" + image},
		Labels:     map[string]string{"tidefly.internal": "true"},
		// The image checks the health of a plane, which this is not.
		Healthcheck: &container.HealthConfig{Test: []string{"NONE"}},
	}, HostConfig: &container.HostConfig{
		SecurityOpt: self.HostConfig.SecurityOpt,
		Mounts:      []mount.Mount{{Type: mount.TypeBind, Source: source, Target: socket}},
	}})
	if err != nil {
		return fmt.Errorf("create the updater: %w", err)
	}
	if _, err := cli.ContainerStart(ctx, created.ID, client.ContainerStartOptions{}); err != nil {
		return fmt.Errorf("start the updater: %w", err)
	}
	return nil
}

// Finish runs in the helper container and reports whether the update worked.
func Finish() bool {
	name, image := os.Getenv(envContainer), os.Getenv(envImage)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	cli, err := Client()
	if err == nil {
		defer func() { _ = cli.Close() }()
		err = Swap(ctx, cli, name, image)
	}
	if err != nil {
		slog.Error("self update failed", "container", name, "image", image, "error", err)
		return false
	}
	// Compose files name "latest", so a container made again from one is the
	// new version and not the one before.
	if err := tagLatest(ctx, cli, image); err != nil {
		slog.Warn("self update: the new image is not tagged latest", "image", image, "error", err)
	}
	slog.Info("self update done", "container", name, "image", image)
	return true
}

func tagLatest(ctx context.Context, cli *client.Client, image string) error {
	repository := image
	if i := strings.LastIndex(image, ":"); i > strings.LastIndex(image, "/") {
		repository = image[:i]
	}
	_, err := cli.ImageTag(ctx, client.ImageTagOptions{Source: image, Target: repository + ":latest"})
	return err
}
