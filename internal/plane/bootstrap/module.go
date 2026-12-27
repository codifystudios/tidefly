// Package bootstrap assembles the plane with Uber Fx.
package bootstrap

import (
	"context"

	"go.uber.org/fx"
)

// Module provides everything the application is made of.
func Module() fx.Option {
	return fx.Options(
		fx.Module("platform", fx.Provide(
			ProvideConfig, ProvideLogger, ProvideDatabase, ProvidePgxPool,
			ProvideEventBus, ProvideMetricsRegistry,
		)),
		fx.Module("runtime", fx.Provide(
			ProvideRuntime, ProvideTraefikProvider, ProvideTraefikIngress, ProvideTemplateLoader,
		)),
		fx.Module("services", fx.Provide(
			ProvideJWTService, ProvideTokenStore, ProvideGitService, ProvideWebhookService,
			ProvideNotificationService, ProvideNotifier, ProvideScheduler, ProvideReconciler,
		)),
		fx.Module("agent", fx.Provide(ProvideCAService, ProvideAgentServer, ProvideAgentClient)),
		fx.Module("jobs", fx.Provide(ProvideJobServer)),
		fx.Provide(NewApp),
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
