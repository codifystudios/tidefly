package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/codifystudios/tidefly/internal/agent/bootstrap"
	"github.com/codifystudios/tidefly/internal/agent/config"
	"github.com/codifystudios/tidefly/internal/agent/update"
	"github.com/codifystudios/tidefly/internal/plane/selfupdate"
)

var version = "0.1.0" // set via ldflags: -X main.version=x.y.z

func main() {
	// Both run beside the agent: in the container that replaces it, and in the
	// new one to see whether it works.
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case selfupdate.Flag:
			if !selfupdate.Finish() {
				os.Exit(1)
			}
			return
		case update.ProbeFlag:
			cfg, err := config.Load()
			if err != nil || !update.Connected(cfg, version) {
				os.Exit(1)
			}
			return
		}
	}
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "fatal: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	app, err := bootstrap.NewApp(version)
	if err != nil {
		return fmt.Errorf("init: %w", err)
	}

	return app.Run(ctx)
}
