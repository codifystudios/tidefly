package webhook

import (
	"context"

	"github.com/codifystudios/tidefly/internal/plane/platform/config"
	"github.com/codifystudios/tidefly/internal/plane/platform/logger"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
	"go.uber.org/fx"
	"gorm.io/gorm"

	"github.com/codifystudios/tidefly/internal/plane/httpx"
)

// Module provides the webhook feature to Fx.
func Module() fx.Option {
	return fx.Module("webhook", fx.Provide(
		func(cfg *config.Config) *Service { return NewService(cfg.App.SecretKey) },
		httpx.AsRoutes(func(db *gorm.DB, queue *river.Client[pgx.Tx], log *logger.Logger, svc *Service) httpx.Routes {
			h := NewHandler(db, queue, log, svc)
			return httpx.Routes{Name: "webhook", Mount: func(r *httpx.Router) { h.RegisterRoutes(r.API, r.Chi, r.Member) }}
		}),
	))
}

// UpgradeSecretsOnStart re-encrypts stored signing secrets when the plane
// starts. Kept out of Module so route-only consumers need no database.
func UpgradeSecretsOnStart() fx.Option {
	return fx.Invoke(func(db *gorm.DB, log *logger.Logger, svc *Service) {
		if err := svc.UpgradeSecrets(context.Background(), db); err != nil {
			log.Error("webhook", "secret upgrade incomplete", err)
		}
	})
}
