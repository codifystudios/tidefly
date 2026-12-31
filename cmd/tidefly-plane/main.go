package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/codifystudios/tidefly/internal/plane/bootstrap"
	"github.com/codifystudios/tidefly/internal/plane/gateway"
	"github.com/codifystudios/tidefly/internal/plane/selfupdate"
	"go.uber.org/fx"
)

var migrateOnly = flag.Bool("migrate-only", false, "run database migrations and exit")

func main() {
	// The same binary finishes a self-update in a helper container, which has no
	// configuration and must not start anything else.
	if len(os.Args) > 1 && os.Args[1] == selfupdate.Flag {
		if !selfupdate.Finish() {
			os.Exit(1)
		}
		return
	}

	// And it is the gateway of a database, in a container that has nothing but
	// its token.
	if len(os.Args) > 1 && os.Args[1] == gateway.Flag {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		err := gateway.Run(ctx)
		stop()
		if err != nil {
			_, _ = fmt.Fprintf(os.Stderr, "fatal: %v\n", err)
			os.Exit(1)
		}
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
