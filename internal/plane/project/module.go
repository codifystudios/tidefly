package project

import (
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/nodes"
	"github.com/codifystudios/tidefly/internal/plane/platform/logger"
	"github.com/codifystudios/tidefly/internal/plane/secret"
	"go.uber.org/fx"
	"gorm.io/gorm"

	"github.com/codifystudios/tidefly/internal/plane/httpx"
)

// Module provides the project feature to Fx.
func Module() fx.Option {
	return fx.Module("project", fx.Provide(
		httpx.AsRoutes(func(db *gorm.DB, rt runtime.Runtime, n *nodes.Nodes, log *logger.Logger, secrets *secret.Store) httpx.Routes {
			h := NewHandler(db, rt, n, log, secrets)
			return httpx.Routes{Name: "project", Mount: func(r *httpx.Router) { h.RegisterRoutes(r.API, r.Member, r.Admin) }}
		}),
	))
}
