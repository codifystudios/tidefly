package dashboard

import (
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/nodes"
	"github.com/codifystudios/tidefly/internal/plane/notification"
	"github.com/codifystudios/tidefly/internal/plane/platform/logger"
	"github.com/codifystudios/tidefly/internal/plane/platform/metrics"
	"go.uber.org/fx"
	"gorm.io/gorm"

	"github.com/codifystudios/tidefly/internal/plane/httpx"
)

// Module provides the dashboard feature to Fx.
func Module() fx.Option {
	return fx.Module("dashboard", fx.Provide(
		httpx.AsRoutes(func(rt runtime.Runtime, n *nodes.Nodes, db *gorm.DB, log *logger.Logger, notifSvc *notification.Service, reg *metrics.Registry) httpx.Routes {
			h := NewHandler(rt, n, db, log, notifSvc, reg)
			return httpx.Routes{Name: "dashboard", Mount: func(r *httpx.Router) { h.RegisterRoutes(r.API, r.Member) }}
		}),
	))
}
