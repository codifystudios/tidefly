package manifest

import (
	"context"

	"github.com/codifystudios/tidefly/internal/plane/agent"
	"github.com/codifystudios/tidefly/internal/plane/git"
	"github.com/codifystudios/tidefly/internal/plane/hosts"
	"github.com/codifystudios/tidefly/internal/plane/infra/ingress"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/nodes"
	"github.com/codifystudios/tidefly/internal/plane/platform/config"
	"github.com/codifystudios/tidefly/internal/plane/platform/logger"
	"github.com/codifystudios/tidefly/internal/plane/template"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
	"go.uber.org/fx"
	"gorm.io/gorm"

	"github.com/codifystudios/tidefly/internal/plane/httpx"
)

// Module provides the manifest feature to Fx.
func Module() fx.Option {
	return fx.Module("manifest", fx.Provide(
		httpx.AsRoutes(func(db *gorm.DB, queue *river.Client[pgx.Tx], log *logger.Logger, gitSvc *git.Service, loader *template.Loader, rt runtime.Runtime, agents *agent.Client, ing ingress.Adapter, cfg *config.Config, databases Databases) httpx.Routes {
			h := NewHandler(db, queue, log, gitSvc, loader, nodes.New(db, rt, agents), ing, func(ctx context.Context) string {
				if !cfg.Traefik.Enabled {
					return ""
				}
				return hosts.Base(ctx, db, cfg.Traefik.BaseDomain)
			})
			h.HideClients(runtime.Rootless(rt))
			h.ReachDatabases(databases)
			return httpx.Routes{Name: "manifest", Mount: func(r *httpx.Router) { h.RegisterRoutes(r.API, r.Member) }}
		}),
	))
}
