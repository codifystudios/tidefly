// Package bootstrap assembles the plane with Uber Fx.
package bootstrap

import (
	"context"

	"go.uber.org/fx"

	"github.com/codifystudios/tidefly/internal/plane/admin"
	"github.com/codifystudios/tidefly/internal/plane/agent"
	"github.com/codifystudios/tidefly/internal/plane/auth"
	"github.com/codifystudios/tidefly/internal/plane/backup"
	"github.com/codifystudios/tidefly/internal/plane/container"
	"github.com/codifystudios/tidefly/internal/plane/dashboard"
	"github.com/codifystudios/tidefly/internal/plane/dbaccess"
	"github.com/codifystudios/tidefly/internal/plane/events"
	"github.com/codifystudios/tidefly/internal/plane/git"
	"github.com/codifystudios/tidefly/internal/plane/image"
	applog "github.com/codifystudios/tidefly/internal/plane/log"
	"github.com/codifystudios/tidefly/internal/plane/manifest"
	"github.com/codifystudios/tidefly/internal/plane/network"
	"github.com/codifystudios/tidefly/internal/plane/notification"
	"github.com/codifystudios/tidefly/internal/plane/project"
	"github.com/codifystudios/tidefly/internal/plane/rollout"
	"github.com/codifystudios/tidefly/internal/plane/setup"
	"github.com/codifystudios/tidefly/internal/plane/system"
	"github.com/codifystudios/tidefly/internal/plane/template"
	"github.com/codifystudios/tidefly/internal/plane/volume"
	"github.com/codifystudios/tidefly/internal/plane/webhook"
	"github.com/codifystudios/tidefly/internal/plane/ws"
)

// Module provides everything the application is made of.
func Module() fx.Option {
	return fx.Options(
		fx.Module("platform", fx.Provide(
			ProvideConfig, ProvideLogger, ProvideDatabase, ProvidePgxPool,
			ProvideEventBus, ProvideMetricsRegistry, ProvideCAService,
		)),
		fx.Module("runtime", fx.Provide(ProvideRuntime, ProvideTraefikProvider, ProvideTraefikIngress)),
		fx.Module("jobs", fx.Provide(
			ProvideJobServer, ProvideRiverClient, ProvideScheduler, ProvideReconciler, ProvideNodes, rollout.NewLocks, ProvideSecretStore,
		)),
		Features(),
		webhook.UpgradeSecretsOnStart(),
		fx.Provide(NewApp),
	)
}

// Features are the modules that bring routes.
func Features() fx.Option {
	return fx.Options(
		admin.Module(), agent.Module(), auth.Module(), backup.Module(), container.Module(),
		dashboard.Module(), events.Module(), git.Module(), image.Module(), applog.Module(),
		manifest.Module(), network.Module(), notification.Module(), project.Module(),
		setup.Module(), system.Module(), dbaccess.Module(), template.Module(), volume.Module(), webhook.Module(), ws.Module(),
	)
}

// Serve runs the application for as long as the Fx app is started.
func Serve() fx.Option {
	return fx.Invoke(func(lc fx.Lifecycle, stop fx.Shutdowner, app *App) {
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		lc.Append(fx.Hook{
			OnStart: func(context.Context) error {
				go func() {
					defer close(done)
					if err := app.Run(ctx); err != nil {
						app.log.Error("app", "stopped with an error", err)
						_ = stop.Shutdown(fx.ExitCode(1))
					}
				}()
				return nil
			},
			OnStop: func(stopCtx context.Context) error {
				cancel()
				select {
				case <-done:
					return nil
				case <-stopCtx.Done():
					return stopCtx.Err()
				}
			},
		})
	})
}
