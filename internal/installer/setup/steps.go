package setup

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/codifystudios/tidefly/internal/installer/assets"
	"github.com/codifystudios/tidefly/internal/installer/env"
)

const (
	imagePlane    = "ghcr.io/codifystudios/tidefly-plane:latest"
	imageUI       = "ghcr.io/codifystudios/tidefly-ui:latest"
	imageProxy    = "traefik:v3.7"
	imageDatabase = "postgres:18-alpine"
)

// command runs the runtime against the socket that was chosen.
func (c config) command(ctx context.Context, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, c.runtime, args...)
	mode := "production"
	if c.dev {
		mode = "development-local"
	}
	cmd.Env = append(os.Environ(), "ENV_TYPE="+mode, "DOCKER_HOST=unix://"+c.socket, "DOCKER_SOCK="+c.socket)
	return cmd
}

func (c config) exec(ctx context.Context, args ...string) error {
	out, err := c.command(ctx, args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s %s: %s: %w", c.runtime, args[0], strings.TrimSpace(string(out)), err)
	}
	return nil
}

func (c config) compose(ctx context.Context, args ...string) error {
	base := []string{"compose", "-f", c.composeFile(), "--env-file", c.envFile()}
	return c.exec(ctx, append(base, args...)...)
}

// downArgs take the services down, also a CrowdSec of an earlier run.
func downArgs(volumes bool) []string {
	args := []string{"--profile", env.ProfileCrowdSec, "down", "--remove-orphans"}
	if volumes {
		args = append(args, "--volumes")
	}
	return args
}

// RollbackArgs takes a failed run down again. Volumes hold the database and the
// certificates, so they go only if this run is the one that made them.
func RollbackArgs(keepData bool) []string {
	return downArgs(!keepData)
}

// hasData reports whether an installation was there before this run.
func hasData(ctx context.Context, c config) bool {
	if _, err := os.Stat(c.envFile()); err == nil {
		return true
	}
	volume := "tidefly_postgres_data"
	if c.dev {
		volume += "_dev"
	}
	// A runtime that is not set up yet has no volumes.
	return !c.needsRuntime && c.command(ctx, "volume", "inspect", volume).Run() == nil
}

func (c config) pull(ctx context.Context) error {
	for _, image := range []string{imagePlane, imageUI, imageProxy, imageDatabase} {
		if err := c.exec(ctx, "pull", image); err != nil {
			return err
		}
	}
	return nil
}

func (c config) writeAssets() error {
	dir := env.PlaneDir()
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	compose := assets.ComposeProduction
	if c.dev {
		compose = assets.ComposeDev
	}
	if err := os.WriteFile(c.composeFile(), compose, 0o640); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "crowdsec-acquis.yaml"), assets.CrowdSecAcquis, 0o640)
}

func (c config) writeEnv() error {
	vars := map[string]string{
		"RUNTIME_TYPE":   c.runtime,
		"RUNTIME_SOCKET": c.socket,
		// Compose mounts DOCKER_SOCK, also the socket of Podman.
		"DOCKER_SOCK": c.socket,
	}
	if !c.dev {
		vars["TRAEFIK_ENABLED"] = strconv.FormatBool(c.domain != "")
		// The CrowdSec step, if chosen, turns these on again.
		vars[env.CrowdSecBouncer] = "false"
		vars[env.ComposeProfiles] = ""
	}
	if c.runtime == podman {
		vars["PODMAN_SOCK"] = c.socket
	}
	if c.domain != "" {
		vars["TRAEFIK_BASE_DOMAIN"] = c.domain
		vars["TRAEFIK_ACME_EMAIL"] = c.acmeEmail
		vars["TRAEFIK_ACME_STAGING"] = strconv.FormatBool(c.staging)
		vars["INSTANCE_URL"] = "https://dashboard." + c.domain
	}
	if err := env.Set(c.envFile(), vars); err != nil {
		return err
	}
	if err := env.EnsureProviderToken(c.envFile()); err != nil {
		return err
	}
	if c.crowdSec {
		return env.EnableCrowdSec(c.envFile())
	}
	return nil
}

func (c config) waitHealthy(ctx context.Context, container string, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	for {
		out, err := c.command(ctx, "inspect", "--format", "{{.State.Health.Status}}", container).Output()
		if err == nil && strings.TrimSpace(string(out)) == "healthy" {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("%s is not healthy: %w", container, ctx.Err())
		case <-time.After(2 * time.Second):
		}
	}
}
