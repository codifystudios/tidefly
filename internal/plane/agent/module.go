package agent

import (
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/platform/ca"
	"github.com/codifystudios/tidefly/internal/plane/platform/config"
	"github.com/codifystudios/tidefly/internal/plane/platform/eventbus"
	"github.com/codifystudios/tidefly/internal/plane/platform/logger"
	"go.uber.org/fx"
	"gorm.io/gorm"

	"github.com/codifystudios/tidefly/internal/plane/httpx"
)

// Module provides the agent feature to Fx.
func Module() fx.Option {
	return fx.Module("agent", fx.Provide(
		func(cfg *config.Config, db *gorm.DB, caService *ca.Service, bus *eventbus.Bus, rt runtime.Runtime) *Server {
			srv := NewServer(db, caService, bus, ":"+cfg.App.AgentGRPCPort)
			srv.HideClients(runtime.Rootless(rt))
			return srv
		},
		func(srv *Server) *Client { return NewClient(srv.Registry()) },
		httpx.AsRoutes(func(db *gorm.DB, caService *ca.Service, client *Client, bus *eventbus.Bus, log *logger.Logger) httpx.Routes {
			h := NewHandler(db, caService, client, bus, log)
			return httpx.Routes{Name: "agent", Mount: func(r *httpx.Router) { h.RegisterRoutes(r.API, r.Chi, r.Member, r.Admin, r.SSE) }}
		}),
	))
}
