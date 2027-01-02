package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/codifystudios/tidefly/internal/plane/agent"
	"github.com/codifystudios/tidefly/internal/plane/auth"
	"github.com/codifystudios/tidefly/internal/plane/dbaccess"
	"github.com/codifystudios/tidefly/internal/plane/gateway"
	"github.com/codifystudios/tidefly/internal/plane/httpx"
	"github.com/codifystudios/tidefly/internal/plane/infra/ingress"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	traefikprovider "github.com/codifystudios/tidefly/internal/plane/infra/traefik"
	"github.com/codifystudios/tidefly/internal/plane/jobs"
	"github.com/codifystudios/tidefly/internal/plane/logmon"
	middleware2 "github.com/codifystudios/tidefly/internal/plane/middleware"
	"github.com/codifystudios/tidefly/internal/plane/models"
	"github.com/codifystudios/tidefly/internal/plane/nodes"
	"github.com/codifystudios/tidefly/internal/plane/notification"
	"github.com/codifystudios/tidefly/internal/plane/platform/ca"
	"github.com/codifystudios/tidefly/internal/plane/platform/config"
	"github.com/codifystudios/tidefly/internal/plane/platform/eventbus"
	applogger "github.com/codifystudios/tidefly/internal/plane/platform/logger"
	"github.com/codifystudios/tidefly/internal/plane/platform/metrics"
	"github.com/codifystudios/tidefly/internal/plane/reconciler"
	"github.com/codifystudios/tidefly/internal/plane/system"
	"github.com/codifystudios/tidefly/internal/plane/webui"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/go-chi/chi/v5"
	"golang.org/x/sync/errgroup"
	"gorm.io/gorm"
)

type App struct {
	cfg             *config.Config
	log             *applogger.Logger
	rt              runtime.Runtime
	db              *gorm.DB
	jwtSvc          *auth.JWTService
	tokenStore      *auth.TokenStore
	traefikProvider *traefikprovider.Provider
	databases       *dbaccess.Manager
	jobServer       *jobs.Server
	notifSvc        *notification.Service
	notifierSvc     *notification.Notifier
	metrics         *metrics.Registry
	caService       *ca.Service
	agentSrv        *agent.Server
	agentClient     *agent.Client
	bus             *eventbus.Bus
	ingress         ingress.Adapter
	reconciler      *reconciler.Reconciler
	nodes           *nodes.Nodes
	routes          []httpx.Routes
}

func NewApp(
	cfg *config.Config,
	log *applogger.Logger,
	rt runtime.Runtime,
	db *gorm.DB,
	jwtSvc *auth.JWTService,
	tokenStore *auth.TokenStore,
	traefikProv *traefikprovider.Provider,
	notifSvc *notification.Service,
	jobServer *jobs.Server,
	notifierSvc *notification.Notifier,
	metricsReg *metrics.Registry,
	caService *ca.Service,
	agentSrv *agent.Server,
	agentClient *agent.Client,
	bus *eventbus.Bus,
	ingressAdapter ingress.Adapter,
	rec *reconciler.Reconciler,
	n *nodes.Nodes,
	routes FeatureRoutes,
	databases *dbaccess.Manager,
) *App {
	app := &App{
		cfg:             cfg,
		log:             log,
		rt:              rt,
		db:              db,
		jwtSvc:          jwtSvc,
		tokenStore:      tokenStore,
		traefikProvider: traefikProv,
		databases:       databases,
		notifSvc:        notifSvc,
		jobServer:       jobServer,
		notifierSvc:     notifierSvc,
		metrics:         metricsReg,
		caService:       caService,
		agentSrv:        agentSrv,
		agentClient:     agentClient,
		bus:             bus,
		ingress:         ingressAdapter,
		reconciler:      rec,
		nodes:           n,
		routes:          routes.Routes,
	}

	log.SetNotifier(
		func(ctx context.Context, sourceID, sourceName string, severity models.NotificationSeverity, msg string) error {
			return notifSvc.Upsert(ctx, sourceID, sourceName, severity, msg)
		},
		func(title, message, level string) {
			notifierSvc.Send(context.Background(), notification.Event{
				Title:   title,
				Message: message,
				Level:   level,
			})
		},
	)

	applogger.SetContextEnricher(middleware2.NewEnricher())

	return app
}

func (a *App) Run(ctx context.Context) error {
	eg, ctx := errgroup.WithContext(ctx)

	if a.cfg.Traefik.Enabled && a.cfg.Traefik.BaseDomain != "" {
		a.log.Info("app", fmt.Sprintf("traefik provider active — dashboard: https://dashboard.%s", a.cfg.Traefik.BaseDomain))
		if a.cfg.Traefik.DashboardEnabled {
			a.log.Info("app", fmt.Sprintf("traefik dashboard exposed (auth-gated): https://dashboard.%s/traefik/dashboard/", a.cfg.Traefik.BaseDomain))
		}
	}

	a.startBackgroundServices(eg, ctx)

	r := a.buildRouter()
	eg.Go(func() error { return a.serveHTTP(ctx, r) })

	return eg.Wait()
}

func (a *App) startBackgroundServices(eg *errgroup.Group, ctx context.Context) {
	if a.cfg.LogWatcher.Enabled {
		eg.Go(func() error {
			logmon.WatchAll(ctx, a.nodes, a.log, a.cfg.LogWatcher, a.notifSvc, a.notifierSvc)
			return nil
		})
		a.log.Info("app", "container log watcher enabled")
	}

	go a.warnAboutLimits(ctx)

	eg.Go(func() error { return a.jobServer.Run(ctx) })
	a.log.Info("app", fmt.Sprintf(
		"background jobs enabled (cleanup: %s, healthcheck: %s)",
		a.cfg.Jobs.CleanupCron, a.cfg.Jobs.HealthCheckCron,
	))

	eg.Go(func() error { return a.reconciler.Run(ctx) })
	a.log.Info("app", "reconciler started (interval: 30s, worker-hosted services included)")

	a.caService.StartExpiryCheck(ctx)
	a.log.Info("app", "CA expiry check started")

	eg.Go(func() error { return a.agentSrv.Start(ctx) })
	a.log.Info("app", fmt.Sprintf("agent gRPC server listening on :%s", a.cfg.App.AgentGRPCPort))

	a.log.Info("app", "WebSocket event bus started")

	system.NewHandler(a.rt, a.log, a.metrics, a.bus, nil).StartVersionRefresh(ctx)
	a.log.Info("app", "version refresh started (interval: 20m)")
}

func (a *App) warnAboutLimits(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if info, err := a.rt.SystemInfo(ctx); err == nil && len(info.MissingLimits) > 0 {
		a.log.Warn("runtime", runtime.LimitsWarning(info.MissingLimits))
	}
}

func (a *App) serveHTTP(ctx context.Context, r http.Handler) error {
	addr := ":" + a.cfg.App.Port
	a.log.Info("app", fmt.Sprintf("starting tidefly-plane on %s (env: %s)", addr, a.cfg.App.Env))
	a.log.Info("app", fmt.Sprintf("OpenAPI docs: http://localhost%s/docs", addr))

	srv := &http.Server{
		Addr:           addr,
		Handler:        r,
		ReadTimeout:    15 * time.Second,
		WriteTimeout:   60 * time.Second,
		IdleTimeout:    120 * time.Second,
		MaxHeaderBytes: 1 << 20,
	}
	go func() {
		<-ctx.Done()
		shutCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutCtx)
	}()

	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		a.log.Error("app", "server stopped", err)
		return err
	}
	return nil
}

// Handler returns the routes of the application without serving them.
func (a *App) Handler() http.Handler { return a.buildRouter() }

func (a *App) buildRouter() http.Handler {
	r := chi.NewRouter()

	r.Use(middleware2.Recover(a.log))
	r.Use(middleware2.RateLimitAPI())
	r.Use(middleware2.RateLimitSignIn())
	r.Use(middleware2.RequestID())
	r.Use(middleware2.CORS())
	r.Use(middleware2.SecurityHeaders())
	r.Use(middleware2.GuardDocs(a.db, traefikprovider.SignedIn(a.jwtSvc, a.tokenStore)))
	r.Use(middleware2.RequestLogger(
		a.log, middleware2.RequestLoggerOptions{
			SlowThreshold: time.Duration(a.cfg.Logger.SlowQueryMS) * time.Millisecond,
		},
	))

	humaConfig := HumaConfig()

	r.Get("/health", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})

	// The Traefik HTTP provider has no token, so only direct private calls get it.
	if a.cfg.Traefik.Enabled && a.cfg.Traefik.ProviderToken == "" {
		a.log.Warn("traefik", "no TRAEFIK_PROVIDER_TOKEN, the routes are open to the private network; see docs/operations.md")
	}
	r.Get("/api/v1/internal/traefik-config", middleware2.DirectPrivate(a.traefikProvider.Handler()))
	// The gateways of databases, each with a token of its own.
	r.Get(gateway.Path, middleware2.DirectPrivate(a.databases.Handler()))

	// Traefik ForwardAuth — validiert Bearer ODER Refresh-Cookie. Bei fehlender
	// Browser-Session → Redirect auf die Tidefly-Login-Seite.
	loginURL := ""
	if a.cfg.Traefik.BaseDomain != "" {
		loginURL = fmt.Sprintf("https://dashboard.%s/login", a.cfg.Traefik.BaseDomain)
	}
	isAdmin := func(ctx context.Context, userID string) bool {
		user, err := auth.NewStore(a.db.WithContext(ctx)).FindByID(userID)
		return err == nil && user.Role == models.RoleAdmin
	}
	r.Get("/api/v1/auth/traefik", traefikprovider.ForwardAuthHandler(a.jwtSvc, a.tokenStore, isAdmin, loginURL))

	humaAPI := humachi.New(r, humaConfig)
	humaAPI.UseMiddleware(middleware2.InjectHumaContext())

	Register(humaAPI, r, a.jwtSvc, a.routes)

	// The dashboard stays outside the API's middleware: its files must not use
	// up the rate limit, and they need a content security policy of their own.
	ui := middleware2.Recover(a.log)(webui.Handler(webui.Files()))
	// The API's routes stay walkable, which its tests rely on.
	return handler{Handler: webui.Split(r, ui), apiRoutes: r}
}

// apiRoutes keeps the embedded field from hiding the method Routes.
type apiRoutes interface{ chi.Routes }

type handler struct {
	http.Handler
	apiRoutes
}
