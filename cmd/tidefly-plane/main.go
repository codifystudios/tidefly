package main

import (
	"context"
	"flag"
	"fmt"
	"os"

	"github.com/codifystudios/tidefly/internal/plane/bootstrap"
	"github.com/codifystudios/tidefly/internal/plane/system"
	"go.uber.org/fx"
)

var migrateOnly = flag.Bool("migrate-only", false, "run database migrations and exit")

func main() {
	// Special one-shot mode: this same binary/image is used as the companion
	// updater container's entrypoint during self-update (see
	// system.spawnSelfUpdateHelper). Must be checked before flag.Parse()/
	// bootstrap, since the helper container has no DB config and shouldn't
	// touch normal app initialization at all.
	if len(os.Args) > 1 && os.Args[1] == "--self-update-finish" {
		system.RunSelfUpdateFinish()
		return
	}

	flag.Parse()
	if err := run(); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "fatal: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	if *migrateOnly {
		app := fx.New(bootstrap.Module(), fx.Invoke(func(*bootstrap.App) {}), fx.NopLogger)
		if err := app.Err(); err != nil {
			return fmt.Errorf("migrate: %w", err)
		}
		fmt.Println("Migrations completed successfully.")
		return nil
	}

	app := fx.New(bootstrap.Module(), bootstrap.Serve(), fx.NopLogger)
	if err := app.Err(); err != nil {
		return fmt.Errorf("init: %w", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), app.StartTimeout())
	defer cancel()
	if err := app.Start(ctx); err != nil {
		return fmt.Errorf("start: %w", err)
	}
	sig := <-app.Wait()

	stopCtx, stop := context.WithTimeout(context.Background(), app.StopTimeout())
	defer stop()
	if err := app.Stop(stopCtx); err != nil {
		return fmt.Errorf("stop: %w", err)
	}
	if sig.ExitCode != 0 {
		return fmt.Errorf("exit code %d", sig.ExitCode)
	}
	return nil
}
