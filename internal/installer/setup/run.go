package setup

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/codifystudios/tidefly/internal/installer/env"
	planeruntime "github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	dockerruntime "github.com/codifystudios/tidefly/internal/plane/infra/runtime/docker"
	podmanruntime "github.com/codifystudios/tidefly/internal/plane/infra/runtime/podman"
)

type step struct {
	label string
	run   func(context.Context) error
}

func install(ctx context.Context, p *prompter, opts Options, f flags, changed func(string) bool) error {
	cfg, err := resolve(ctx, p, opts, f, changed)
	if err != nil {
		return err
	}
	// Before anything changes: Traefik would fail halfway through.
	if !cfg.dev && rootless(cfg, opts.Root) {
		if err := checkWebPorts(opts.PortStart); err != nil {
			return err
		}
	}
	if cfg.needsRuntime {
		p.printf("Setting up %s ...\n", cfg.runtime)
		if err := installRuntime(ctx, cfg.runtime, opts.Root); err != nil {
			return err
		}
	}
	// On every run: an earlier one may have stopped right here.
	if !cfg.dev && rootless(cfg, opts.Root) {
		if err := enableLinger(ctx); err != nil {
			return err
		}
	}
	if cfg.needsRuntime {
		if !available(ctx, cfg.runtime, cfg.socket) {
			return fmt.Errorf("%s still does not answer on %s", cfg.runtime, cfg.socket)
		}
	}
	if err := cfg.exec(ctx, "compose", "version"); err != nil {
		return fmt.Errorf("compose is needed, install docker-compose-plugin or podman-compose: %w", err)
	}

	if err := start(ctx, p, opts, cfg); err != nil {
		return err
	}

	// Not part of the steps: a problem with SSH protection leaves a running Tidefly.
	if cfg.fail2ban {
		p.printf("Installing Fail2ban ...\n")
		if err := installFail2ban(ctx, opts.Jail, p.out); err != nil {
			p.printf("Warning: Fail2ban is not set up: %v\n", err)
		}
	}
	if cfg.admin != nil {
		created, err := createAdmin(ctx, opts.API, *cfg.admin)
		if err != nil {
			return fmt.Errorf("the administrator was not created, although Tidefly runs: %w\n"+
				"Run the installer again with --admin-email to retry", err)
		}
		if created {
			p.printf("Administrator %s is ready.\n", cfg.admin.Email)
		} else {
			p.printf("There is an account already, so %s was not created.\n", cfg.admin.Email)
		}
	}
	summary(ctx, p, cfg)
	return nil
}

func steps(p *prompter, opts Options, cfg config) []step {
	secrets := step{"Generating secrets", func(context.Context) error { return env.Create(cfg.envFile(), cfg.dev) }}
	files := step{"Writing compose files", func(context.Context) error { return cfg.writeAssets() }}
	settings := step{"Writing settings", func(context.Context) error { return cfg.writeEnv() }}
	// With the profile, so that a CrowdSec of an earlier run goes too.
	cleanup := step{"Removing old containers", func(ctx context.Context) error {
		return cfg.compose(ctx, downArgs(false)...)
	}}
	healthy := func(label, container string, timeout time.Duration) step {
		return step{label, func(ctx context.Context) error { return cfg.waitHealthy(ctx, container, timeout) }}
	}
	up := func(label string, services ...string) step {
		return step{label, func(ctx context.Context) error {
			return cfg.compose(ctx, append([]string{"up", "-d"}, services...)...)
		}}
	}

	if cfg.dev {
		all := []step{
			secrets, files, settings, cleanup,
			up("Starting Postgres and Traefik", "postgres", "traefik"),
			healthy("Waiting for Postgres", "tidefly_postgres_dev", 90*time.Second),
		}
		if cfg.admin != nil {
			all = append(all, step{"Waiting for your backend", func(ctx context.Context) error {
				const start = "\nStart it with: moon run backend:dev\n"
				if p.terminal {
					return p.enter(ctx, start+"Press Enter when it runs. ")
				}
				p.printf("%s", start)
				return waitAPI(ctx, opts.API, 2*time.Minute)
			}})
		}
		return all
	}

	core := []string{"postgres", "traefik"}
	if cfg.crowdSec {
		core = append(core, env.ProfileCrowdSec)
	}
	return []step{
		{"Pulling images", cfg.pull},
		secrets, files, settings, cleanup,
		up("Starting Postgres and Traefik", core...),
		healthy("Waiting for Postgres", "tidefly_postgres", 90*time.Second),
		up("Starting the plane", "backend"),
		healthy("Waiting for the backend", "tidefly_backend", 2*time.Minute),
	}
}

// start runs the steps and takes everything down again if one fails.
func start(ctx context.Context, p *prompter, opts Options, cfg config) error {
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()

	all := steps(p, opts, cfg)
	for i, s := range all {
		p.printf("[%d/%d] %s ...\n", i+1, len(all), s.label)
		err := s.run(ctx)
		if err == nil {
			err = ctx.Err()
		}
		if err == nil {
			continue
		}
		err = fmt.Errorf("%s: %w", s.label, err)
		if _, statErr := os.Stat(cfg.composeFile()); statErr != nil {
			return err
		}
		if _, statErr := os.Stat(cfg.envFile()); statErr != nil {
			return err
		}
		p.printf("Failed, taking the containers down again ...\n")
		back, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Minute)
		defer cancel()
		switch rollback := cfg.compose(back, RollbackArgs(cfg.existing)...); {
		case rollback != nil:
			// The settings stay: they hold the password of the database.
			p.printf("Warning: that failed too: %v\n", rollback)
		case !cfg.existing:
			// Without data the settings of this run would pass for an installation.
			if remove := os.Remove(cfg.envFile()); remove != nil {
				p.printf("Warning: %v\n", remove)
			}
		}
		return err
	}
	return nil
}

func summary(ctx context.Context, p *prompter, cfg config) {
	port := env.Get(cfg.envFile(), "APP_PORT")
	api := "http://localhost:" + port
	p.printf("\nTidefly is set up.\n\n")
	switch {
	case cfg.dev:
		p.printf("  Backend    moon run backend:dev   %s\n", api)
		p.printf("  Dashboard  moon run web:dev       http://localhost:5173\n")
		p.printf("  Settings   %s\n", cfg.envFile())
	default:
		p.printf("  Dashboard  https://dashboard.%s\n", cfg.domain)
		p.printf("  API docs   https://dashboard.%s/docs\n", cfg.domain)
	}
	if missing := missingLimits(ctx, cfg); len(missing) > 0 {
		p.printf("\nWarning: %s\n", planeruntime.LimitsWarning(missing))
	}
}

// missingLimits asks the runtime what it cannot enforce.
func missingLimits(ctx context.Context, cfg config) []string {
	connect := func() (planeruntime.Runtime, error) { return dockerruntime.New(cfg.socket, nil) }
	if cfg.runtime == podman {
		connect = func() (planeruntime.Runtime, error) { return podmanruntime.New(cfg.socket, nil) }
	}
	rt, err := connect()
	if err != nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	info, err := rt.SystemInfo(ctx)
	if err != nil {
		return nil
	}
	return info.MissingLimits
}
