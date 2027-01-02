package bootstrap

import (
	"context"
	"fmt"

	"github.com/codifystudios/tidefly/internal/workerlink"

	"github.com/codifystudios/tidefly/internal/plane/hosts"
	"github.com/codifystudios/tidefly/internal/plane/manifest"
	"github.com/codifystudios/tidefly/internal/plane/nodes"
	"github.com/codifystudios/tidefly/internal/plane/reconciler"
	"github.com/codifystudios/tidefly/internal/plane/rollout"
	"github.com/codifystudios/tidefly/internal/plane/scheduler"
	"github.com/codifystudios/tidefly/internal/plane/secret"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivermigrate"
	"go.uber.org/fx"
	"gorm.io/gorm"

	"github.com/codifystudios/tidefly/internal/plane/agent"
	"github.com/codifystudios/tidefly/internal/plane/git"
	"github.com/codifystudios/tidefly/internal/plane/infra/database"
	"github.com/codifystudios/tidefly/internal/plane/infra/ingress"
	traefikingress "github.com/codifystudios/tidefly/internal/plane/infra/ingress/traefik"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime/docker"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime/podman"
	traefikprovider "github.com/codifystudios/tidefly/internal/plane/infra/traefik"
	"github.com/codifystudios/tidefly/internal/plane/jobs"
	"github.com/codifystudios/tidefly/internal/plane/notification"
	"github.com/codifystudios/tidefly/internal/plane/platform/ca"
	"github.com/codifystudios/tidefly/internal/plane/platform/config"
	"github.com/codifystudios/tidefly/internal/plane/platform/crypto"
	"github.com/codifystudios/tidefly/internal/plane/platform/eventbus"
	applogger "github.com/codifystudios/tidefly/internal/plane/platform/logger"
	"github.com/codifystudios/tidefly/internal/plane/platform/metrics"
)

func ProvideConfig() (*config.Config, error) {
	return config.Load()
}

func ProvideLogger(cfg *config.Config) (*applogger.Logger, error) {
	dbLogLevel := applogger.DBLogWarnAndAbove
	switch cfg.Logger.DBLevel {
	case "error":
		dbLogLevel = applogger.DBLogErrorAndAbove
	case "none":
		dbLogLevel = applogger.DBLogNone
	}
	log, err := applogger.New(cfg.IsDevelopment(), nil, applogger.WithDBLogLevel(dbLogLevel))
	if err != nil {
		return nil, err
	}
	return log, nil
}

func ProvideDatabase(cfg *config.Config, log *applogger.Logger) (*gorm.DB, error) {
	db, err := database.Connect(cfg.Database.URL, cfg.IsDevelopment())
	if err != nil {
		return nil, err
	}
	if err := database.Migrate(context.Background(), db); err != nil {
		return nil, err
	}
	db = db.Session(&gorm.Session{
		Logger: applogger.NewGORMLogger(cfg.IsDevelopment(), cfg.Logger.SlowQueryMS),
	})
	log.SetDB(db)
	return db, nil
}

func ProvidePgxPool(lc fx.Lifecycle, cfg *config.Config) (*pgxpool.Pool, error) {
	pool, err := pgxpool.New(context.Background(), cfg.Database.URL)
	if err != nil {
		return nil, fmt.Errorf("pgxpool: %w", err)
	}
	if err := pool.Ping(context.Background()); err != nil {
		pool.Close()
		return nil, fmt.Errorf("pgxpool: ping failed: %w", err)
	}
	lc.Append(fx.StopHook(pool.Close))
	return pool, nil
}

func ProvideRuntime(cfg *config.Config, db *gorm.DB) (runtime.Runtime, error) {
	switch runtime.RuntimeType(cfg.Runtime.Type) {
	case runtime.RuntimeDocker:
		return docker.New(cfg.Runtime.SocketPath, db)
	case runtime.RuntimePodman:
		return podman.New(cfg.Runtime.SocketPath, db)
	default:
		if d, err := docker.New(cfg.Runtime.SocketPath, db); err == nil {
			if err := d.Ping(context.Background()); err == nil {
				return d, nil
			}
		}
		if p, err := podman.New(cfg.Runtime.SocketPath, db); err == nil {
			if err := p.Ping(context.Background()); err == nil {
				return p, nil
			}
		}
		return nil, fmt.Errorf("no container runtime found: neither docker nor podman is reachable")
	}
}

func ProvideTraefikProvider(
	cfg *config.Config, db *gorm.DB, caService *ca.Service, log *applogger.Logger, rt runtime.Runtime,
) *traefikprovider.Provider {
	provider := traefikprovider.NewProvider(db, cfg.Traefik, cfg.IsDevelopment())
	provider.ReachWorkers(caService.IngressLink(workerlink.ClientName))
	provider.HideClients(runtime.Rootless(rt))
	if cfg.Traefik.Enabled && cfg.Traefik.ProviderToken == "" {
		log.Warnw("traefik", "no provider token, services on workers are not routed")
	}
	return provider
}

func ProvideTraefikIngress() ingress.Adapter {
	return traefikingress.NewAdapter()
}

func ProvideEventBus(db *gorm.DB) *eventbus.Bus {
	bus := eventbus.New()
	bus.SetMembershipStore(db)
	return bus
}

func ProvideMetricsRegistry() *metrics.Registry {
	return metrics.New()
}

func ProvideNodes(db *gorm.DB, rt runtime.Runtime, client *agent.Client) *nodes.Nodes {
	return nodes.New(db, rt, client)
}

func ProvideReconciler(
	db *gorm.DB,
	n *nodes.Nodes,
	ing ingress.Adapter,
	notifSvc *notification.Service,
	log *applogger.Logger,
	locks *rollout.Locks,
	secrets *secret.Store,
) *reconciler.Reconciler {
	return reconciler.New(db, n, ing, notifSvc, log, locks, secrets)
}

func ProvideSecretStore(cfg *config.Config, db *gorm.DB) (*secret.Store, error) {
	encKey, err := crypto.KeyFromBase64(cfg.App.EncryptionKey)
	if err != nil {
		return nil, fmt.Errorf("secrets: invalid encryption key: %w", err)
	}
	return secret.NewStore(db, encKey), nil
}

func ProvideScheduler(db *gorm.DB) *scheduler.Scheduler {
	return scheduler.New(db)
}

func ProvideJobServer(
	cfg *config.Config,
	pool *pgxpool.Pool,
	n *nodes.Nodes,
	db *gorm.DB,
	log *applogger.Logger,
	notifSvc *notification.Service,
	notifier *notification.Notifier,
	metricsReg *metrics.Registry,
	ingressAdapter ingress.Adapter,
	sched *scheduler.Scheduler,
	rec *reconciler.Reconciler,
	locks *rollout.Locks,
	bus *eventbus.Bus,
	gitSvc *git.Service,
	secrets *secret.Store,
) (*jobs.Server, error) {
	ctx := context.Background()
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return nil, fmt.Errorf("river migrate: acquire conn: %w", err)
	}
	defer conn.Release()

	migrator, err := rivermigrate.New(riverpgxv5.New(pool), &rivermigrate.Config{})
	if err != nil {
		return nil, fmt.Errorf("river migrator: %w", err)
	}
	if _, err := migrator.Migrate(ctx, rivermigrate.DirectionUp, &rivermigrate.MigrateOpts{}); err != nil {
		return nil, fmt.Errorf("river migrate: %w", err)
	}

	// Before any job can claim a domain for a service.
	if err := manifest.ReserveDomains(ctx, db, hosts.Own(cfg.Traefik.BaseDomain)); err != nil {
		return nil, fmt.Errorf("reserve domains: %w", err)
	}

	srv, err := jobs.NewServer(pool, cfg.Jobs, n, db, log, notifSvc, notifier, metricsReg, ingressAdapter, sched, rec, locks, bus, gitSvc, secrets)
	if err != nil {
		return nil, err
	}
	return srv, nil
}

func ProvideCAService(cfg *config.Config, db *gorm.DB) (*ca.Service, error) {
	encKey, err := crypto.KeyFromBase64(cfg.App.EncryptionKey)
	if err != nil {
		return nil, fmt.Errorf("ca: invalid encryption key: %w", err)
	}
	svc := ca.New(db, encKey)
	if err := svc.Init(); err != nil {
		return nil, fmt.Errorf("ca: init failed: %w", err)
	}
	return svc, nil
}

// ProvideRiverClient lets features queue jobs.
func ProvideRiverClient(srv *jobs.Server) *river.Client[pgx.Tx] {
	return srv.Client()
}
