package bootstrap

import (
	"context"

	"github.com/danielgtaylor/huma/v2"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
	"gorm.io/gorm"

	"github.com/codifystudios/tidefly/internal/plane/access"
	"github.com/codifystudios/tidefly/internal/plane/admin"
	"github.com/codifystudios/tidefly/internal/plane/agent"
	"github.com/codifystudios/tidefly/internal/plane/auth"
	"github.com/codifystudios/tidefly/internal/plane/backup"
	"github.com/codifystudios/tidefly/internal/plane/container"
	"github.com/codifystudios/tidefly/internal/plane/dashboard"
	"github.com/codifystudios/tidefly/internal/plane/deploy"
	"github.com/codifystudios/tidefly/internal/plane/events"
	"github.com/codifystudios/tidefly/internal/plane/git"
	"github.com/codifystudios/tidefly/internal/plane/image"
	applog "github.com/codifystudios/tidefly/internal/plane/log"
	"github.com/codifystudios/tidefly/internal/plane/manifest"
	middleware2 "github.com/codifystudios/tidefly/internal/plane/middleware"
	"github.com/codifystudios/tidefly/internal/plane/network"
	"github.com/codifystudios/tidefly/internal/plane/notification"
	"github.com/codifystudios/tidefly/internal/plane/project"
	"github.com/codifystudios/tidefly/internal/plane/setup"
	"github.com/codifystudios/tidefly/internal/plane/system"
	"github.com/codifystudios/tidefly/internal/plane/template"
	"github.com/codifystudios/tidefly/internal/plane/volume"
	"github.com/codifystudios/tidefly/internal/plane/webhook"
	"github.com/codifystudios/tidefly/internal/plane/ws"

	"github.com/codifystudios/tidefly/internal/plane/infra/ingress"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/platform/ca"
	"github.com/codifystudios/tidefly/internal/plane/platform/eventbus"
	applogger "github.com/codifystudios/tidefly/internal/plane/platform/logger"
	"github.com/codifystudios/tidefly/internal/plane/platform/metrics"
)

func jwtValidator(jwtSvc *auth.JWTService) func(string) (*middleware2.SessionUser, error) {
	return func(token string) (*middleware2.SessionUser, error) {
		claims, err := jwtSvc.ValidateAccessToken(token)
		if err != nil {
			return nil, err
		}
		return &middleware2.SessionUser{
			UserID: claims.UserID,
			Email:  claims.Email,
			Role:   claims.Role,
		}, nil
	}
}

func Register(
	api huma.API,
	r chi.Router,
	jwtSvc *auth.JWTService,
	tokenStore *auth.TokenStore,
	rt runtime.Runtime,
	db *gorm.DB,
	log *applogger.Logger,
	templateLoader *template.Loader,
	notifSvc *notification.Service,
	gitSvc *git.Service,
	webhookSvc *webhook.Service,
	riverClient *river.Client[pgx.Tx],
	notifier *notification.Notifier,
	metricsReg *metrics.Registry,
	caService *ca.Service,
	agentClient *agent.Client,
	bus *eventbus.Bus,
	ingressAdapter ingress.Adapter,
	cookieDomain string,
) {
	deployer := deploy.New(rt, db)

	access.SetUserReader(func(ctx context.Context) *access.UserInfo {
		u := middleware2.UserFromHumaCtx(ctx)
		if u == nil {
			return nil
		}
		return &access.UserInfo{UserID: u.UserID, Email: u.Email, Role: u.Role}
	})

	validate := jwtValidator(jwtSvc)

	setup.NewHandler(db).RegisterRoutes(api)

	requireAuth := middleware2.RequireAuthHuma(api, validate)
	requireAdmin := middleware2.RequireAdminHuma(api)
	sseAuth := middleware2.RequireAuthSSE(validate)

	mw := huma.Middlewares{requireAuth}
	adminMw := huma.Middlewares{requireAuth, requireAdmin}

	// ── WebSocket ─────────────────────────────────────────────────────────────
	ws.NewHandler(bus, jwtSvc, log, metricsReg).RegisterRoutes(r)

	// ── Events SSE ────────────────────────────────────────────────────────────
	events.NewHandler(rt).RegisterSSERoutes(r, sseAuth)

	// ── Auth ──────────────────────────────────────────────────────────────────
	r.Group(func(r chi.Router) {
		r.Use(middleware2.RateLimitAuth())
		auth.NewHandler(db, jwtSvc, tokenStore, log, cookieDomain).RegisterRoutes(api, mw)
	})

	// ── REST ──────────────────────────────────────────────────────────────────
	admin.NewHandler(db, log, notifier).RegisterRoutes(api, adminMw)
	git.NewHandler(gitSvc, db, log, bus).RegisterRoutes(api, mw)
	image.NewHandler(rt, bus).RegisterRoutes(api, mw, adminMw)
	network.NewHandler(rt, log, db, bus).RegisterRoutes(api, mw, adminMw)
	notification.NewHandler(notifSvc).RegisterRoutes(api, mw)
	project.NewHandler(db, rt, log).RegisterRoutes(api, mw)
	template.NewHandler(templateLoader).RegisterRoutes(api, mw)
	volume.NewHandler(rt, deployer, db, log, bus).RegisterRoutes(api, mw, adminMw)
	manifest.NewHandler(db, deployer, riverClient, log, gitSvc, templateLoader, rt, ingressAdapter).RegisterRoutes(api, mw)
	dashboard.NewHandler(rt, db, log, notifSvc, metricsReg).RegisterRoutes(api, mw)

	// ── REST + SSE ────────────────────────────────────────────────────────────
	agent.NewHandler(db, caService, agentClient, bus, log).RegisterRoutes(api, r, mw, adminMw, sseAuth)
	backup.NewHandler(db).RegisterRoutes(api, r, mw, adminMw, sseAuth)
	container.NewHandler(rt, db, log, bus).RegisterRoutes(api, r, mw, sseAuth)
	applog.NewHandler(db).RegisterRoutes(api, r, mw, adminMw, sseAuth)
	webhook.NewHandler(db, riverClient, log, webhookSvc).RegisterRoutes(api, r, mw)

	// ── System ────────────────────────────────────────────────────────────────
	sysh := system.NewHandler(rt, log, metricsReg, bus)
	sysh.RegisterRoutes(api, mw, adminMw)
	sysh.RegisterSSERoutes(r, sseAuth)
}
