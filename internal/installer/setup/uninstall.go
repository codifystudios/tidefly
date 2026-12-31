package setup

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/codifystudios/tidefly/internal/installer/env"
	"github.com/spf13/cobra"
)

func uninstallCommand(opts Options) *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:   "uninstall",
		Short: "Remove Tidefly with its containers, volumes and settings",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return uninstall(cmd.Context(), newPrompter(opts, yes))
		},
	}
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "do not ask for confirmation")
	return cmd
}

// installed returns how Tidefly was set up, as far as the settings tell.
func installed() config {
	var cfg config
	for _, dev := range []bool{false, true} {
		file := config{dev: dev}.envFile()
		if cfg.runtime = env.Get(file, "RUNTIME_TYPE"); cfg.runtime != "" {
			cfg.socket = env.Get(file, "RUNTIME_SOCKET")
			break
		}
	}
	if cfg.runtime == "" {
		cfg.runtime = docker
		if _, err := exec.LookPath(docker); err != nil {
			cfg.runtime = podman
		}
	}
	if cfg.socket == "" {
		cfg.socket = defaultSocket(cfg.runtime)
	}
	return cfg
}

func uninstall(ctx context.Context, p *prompter) error {
	cfg := installed()
	if !p.yes {
		if !p.terminal {
			return errors.New("without a terminal uninstall needs --yes")
		}
		p.printf("This removes every Tidefly container of %s, also the services you deployed,\n"+
			"the database with its volumes and the settings in %s.\n", cfg.runtime, env.PlaneDir())
		answer, err := p.ask(`Type "yes" to go on`, "")
		if err != nil {
			return err
		}
		if answer != "yes" {
			return errors.New("nothing was removed")
		}
	}

	// First, and a failure stops here: without the settings nobody opens the
	// database that would stay behind.
	for _, dev := range []bool{false, true} {
		stack := cfg
		stack.dev = dev
		if _, err := os.Stat(stack.composeFile()); errors.Is(err, fs.ErrNotExist) {
			continue
		}
		p.printf("Stopping the services of %s ...\n", filepath.Base(stack.composeFile()))
		if err := stack.compose(ctx, downArgs(true)...); err != nil {
			return err
		}
	}

	p.printf("Removing containers, networks and images ...\n")
	// The deployed services and the gateways of their databases.
	for _, label := range []string{"tidefly.service", "tidefly.gateway"} {
		for _, id := range cfg.list(ctx, "ps", "-a", "--filter", "label="+label, "--format", "{{.ID}}") {
			if err := cfg.exec(ctx, "rm", "-f", id); err != nil {
				p.printf("Warning: %v\n", err)
			}
		}
	}
	for _, name := range cfg.list(ctx, "network", "ls", "--format", "{{.Name}}") {
		if !strings.HasPrefix(name, "tidefly_") {
			continue
		}
		if err := cfg.exec(ctx, "network", "rm", name); err != nil {
			p.printf("Warning: %v\n", err)
		}
	}
	// Without -f, so that an image somebody else uses stays.
	for _, image := range []string{imagePlane, imageUI, imageProxy} {
		_ = cfg.command(ctx, "rmi", image).Run()
	}

	if err := removeFiles(env.PlaneDir()); err != nil {
		return fmt.Errorf("remove settings: %w", err)
	}
	p.printf("Tidefly is removed.\n")
	return nil
}

func (c config) list(ctx context.Context, args ...string) []string {
	out, err := c.command(ctx, args...).Output()
	if err != nil {
		return nil
	}
	return strings.Fields(string(out))
}

// removeFiles removes what the installer wrote. The directory goes only if it
// is empty then: TIDEFLY_DIR may name one that holds other things.
func removeFiles(dir string) error {
	for _, name := range []string{".env", ".env.dev", "docker-compose.yaml", "docker-compose.dev.yaml", "crowdsec-acquis.yaml"} {
		if err := os.Remove(filepath.Join(dir, name)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	_ = os.Remove(dir)
	return nil
}
