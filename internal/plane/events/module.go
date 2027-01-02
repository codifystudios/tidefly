package events

import (
	"github.com/codifystudios/tidefly/internal/plane/httpx"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"go.uber.org/fx"
	"gorm.io/gorm"
)

// Module provides the events feature to Fx.
func Module() fx.Option {
	return fx.Module("events", fx.Provide(
		httpx.AsRoutes(func(rt runtime.Runtime, db *gorm.DB) httpx.Routes {
			h := NewHandler(rt, db)
			return httpx.Routes{Name: "events", Mount: func(r *httpx.Router) { h.RegisterSSERoutes(r.Chi, r.SSE) }}
		}),
	))
}
