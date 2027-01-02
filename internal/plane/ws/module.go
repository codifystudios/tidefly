package ws

import (
	"github.com/codifystudios/tidefly/internal/plane/auth"
	"github.com/codifystudios/tidefly/internal/plane/platform/eventbus"
	"github.com/codifystudios/tidefly/internal/plane/platform/logger"
	"github.com/codifystudios/tidefly/internal/plane/platform/metrics"
	"go.uber.org/fx"
	"gorm.io/gorm"

	"github.com/codifystudios/tidefly/internal/plane/httpx"
)

// Module provides the ws feature to Fx.
func Module() fx.Option {
	return fx.Module("ws", fx.Provide(
		httpx.AsRoutes(func(db *gorm.DB, bus *eventbus.Bus, jwtSvc *auth.JWTService, log *logger.Logger, reg *metrics.Registry) httpx.Routes {
			h := NewHandler(db, bus, jwtSvc, log, reg)
			return httpx.Routes{Name: "ws", Mount: func(r *httpx.Router) { h.RegisterRoutes(r.Chi) }}
		}),
	))
}
