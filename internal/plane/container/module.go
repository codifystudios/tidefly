package container

import (
	"github.com/codifystudios/tidefly/internal/plane/nodes"
	"github.com/codifystudios/tidefly/internal/plane/platform/eventbus"
	"github.com/codifystudios/tidefly/internal/plane/platform/logger"
	"go.uber.org/fx"
	"gorm.io/gorm"

	"github.com/codifystudios/tidefly/internal/plane/httpx"
)

// Module provides the container feature to Fx.
func Module() fx.Option {
	return fx.Module("container", fx.Provide(
		httpx.AsRoutes(func(n *nodes.Nodes, db *gorm.DB, log *logger.Logger, bus *eventbus.Bus) httpx.Routes {
			h := NewHandler(n, db, log, bus)
			return httpx.Routes{Name: "container", Mount: func(r *httpx.Router) { h.RegisterRoutes(r.API, r.Chi, r.Member, r.SSE) }}
		}),
	))
}
