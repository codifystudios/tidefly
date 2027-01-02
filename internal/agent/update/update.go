// Package update lets an agent replace itself with a newer one.
package update

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/moby/moby/client"

	"github.com/codifystudios/tidefly/internal/agent/config"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/selfupdate"
)

const (
	// ProbeFlag makes the binary say whether the agent reached the plane.
	ProbeFlag = "--probe"

	binary = "/tidefly-agent"
	images = "ghcr.io/codifystudios/tidefly-agent"
)

var release = regexp.MustCompile(`^\d+\.\d+\.\d+(-[0-9A-Za-z.]+)?$`)

// Updater replaces the agent with the one of the version.
type Updater func(ctx context.Context, version string) error

// Unavailable is the updater of an agent that cannot replace itself.
func Unavailable(context.Context, string) error {
	return errors.New("this agent cannot replace itself")
}

// Replace pulls the image and lets a helper swap the container of the agent.
func Replace(cfg *config.Config, pull func(context.Context, string) error) Updater {
	return func(ctx context.Context, version string) error {
		// Nothing but a release of our own image is run.
		if !release.MatchString(version) {
			return fmt.Errorf("%q is no version", version)
		}
		image := images + ":" + version
		if err := pull(ctx, image); err != nil {
			return fmt.Errorf("pull %s: %w", image, err)
		}
		socket := socketOf(cfg)
		cli, err := client.New(client.WithHost("unix://" + socket))
		if err != nil {
			return fmt.Errorf("runtime client: %w", err)
		}
		defer func() { _ = cli.Close() }()
		name := cmp.Or(os.Getenv("TIDEFLY_CONTAINER_NAME"), "tidefly-agent")
		slog.Info("agent: handing over to the new version", "image", image)
		return selfupdate.HandOver(ctx, cli, name, image, selfupdate.Helper{
			Binary: binary, Socket: socket, Probe: []string{binary, ProbeFlag},
		})
	}
}

// socketOf is the socket the agent talks to, as its runtime client picks it.
func socketOf(cfg *config.Config) string {
	usual := "/var/run/docker.sock"
	if runtime.RuntimeType(cfg.Runtime.Type) == runtime.RuntimePodman {
		usual = runtime.DefaultPodmanSocket()
	}
	return strings.TrimPrefix(cmp.Or(cfg.Runtime.SocketPath, usual), "unix://")
}

// The marker says which version has a connection to the plane.
func marker(cfg *config.Config) string { return filepath.Join(cfg.CertDir(), "connected") }

// Note records that the plane took the connection of this version.
func Note(cfg *config.Config, version string) {
	if err := os.WriteFile(marker(cfg), []byte(version), 0o600); err != nil {
		slog.Warn("agent: connection not noted, an update would be taken back", "error", err)
	}
}

// Forget removes what Note recorded.
func Forget(cfg *config.Config) { _ = os.Remove(marker(cfg)) }

// Connected reports whether an agent of this version reaches the plane.
func Connected(cfg *config.Config, version string) bool {
	got, err := os.ReadFile(marker(cfg))
	return err == nil && string(got) == version
}
