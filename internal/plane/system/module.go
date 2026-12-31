package system

import (
	"context"

	"gorm.io/gorm"

	"github.com/codifystudios/tidefly/internal/plane/hosts"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/platform/config"
	"github.com/codifystudios/tidefly/internal/plane/platform/eventbus"
	"github.com/codifystudios/tidefly/internal/plane/platform/logger"
	"github.com/codifystudios/tidefly/internal/plane/platform/metrics"
	"go.uber.org/fx"

	"github.com/codifystudios/tidefly/internal/plane/httpx"
)

// Module provides the system feature to Fx.
func Module() fx.Option {
	return fx.Module("system", fx.Provide(
		httpx.AsRoutes(func(
			rt runtime.Runtime, log *logger.Logger, reg *metrics.Registry, bus *eventbus.Bus,
			db *gorm.DB, cfg *config.Config,
		) httpx.Routes {
			h := NewHandler(rt, log, reg, bus, func(ctx context.Context) string {
				if !cfg.Traefik.Enabled {
					return ""
				}
				return hosts.Base(ctx, db, cfg.Traefik.BaseDomain)
			})
			return httpx.Routes{Name: "system", Mount: func(r *httpx.Router) {
				h.RegisterRoutes(r.API, r.Member, r.Admin)
				h.RegisterSSERoutes(r.Chi, r.SSE)
			}}
		}),
	))
}
