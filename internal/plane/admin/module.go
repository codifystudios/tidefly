package admin

import (
	"github.com/codifystudios/tidefly/internal/plane/models"
	"github.com/codifystudios/tidefly/internal/plane/notification"
	"github.com/codifystudios/tidefly/internal/plane/platform/config"
	"github.com/codifystudios/tidefly/internal/plane/platform/logger"
	"go.uber.org/fx"
	"gorm.io/gorm"

	"github.com/codifystudios/tidefly/internal/plane/httpx"
)

// createSettings stores the defaults in a new installation. Without them
// everything that reads the settings takes all of it for switched off.
func createSettings(db *gorm.DB) error {
	var settings models.SystemSettings
	return NewStore(db).FirstOrCreateSettings(&settings)
}

// Module provides the admin feature to Fx.
func Module() fx.Option {
	return fx.Module("admin", fx.Invoke(func(lc fx.Lifecycle, db *gorm.DB) {
		lc.Append(fx.StartHook(func() error { return createSettings(db) }))
	}), fx.Provide(
		httpx.AsRoutes(func(
			db *gorm.DB, log *logger.Logger, notifier *notification.Notifier, cfg *config.Config,
		) httpx.Routes {
			h := NewHandler(db, log, notifier, cfg.Traefik.BaseDomain)
			return httpx.Routes{Name: "admin", Mount: func(r *httpx.Router) { h.RegisterRoutes(r.API, r.Admin) }}
		}),
	))
}
