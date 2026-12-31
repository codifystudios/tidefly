package jobs

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivertype"
	"gorm.io/gorm"

	"github.com/codifystudios/tidefly/internal/plane/infra/ingress"
	"github.com/codifystudios/tidefly/internal/plane/nodes"
	"github.com/codifystudios/tidefly/internal/plane/notification"
	"github.com/codifystudios/tidefly/internal/plane/platform/config"
	"github.com/codifystudios/tidefly/internal/plane/platform/eventbus"
	"github.com/codifystudios/tidefly/internal/plane/platform/logger"
	"github.com/codifystudios/tidefly/internal/plane/platform/metrics"
	"github.com/codifystudios/tidefly/internal/plane/reconciler"
	"github.com/codifystudios/tidefly/internal/plane/rollout"
	"github.com/codifystudios/tidefly/internal/plane/scheduler"
	"github.com/codifystudios/tidefly/internal/plane/secret"
)

const (
	queueCritical = "critical"
	queueLow      = "low"
	queueDefault  = river.QueueDefault
)

type Server struct {
	river  *river.Client[pgx.Tx]
	pool   *pgxpool.Pool
	cfg    config.JobsConfig
	log    *logger.Logger
	svc    *ServiceWorkers
	system *SystemWorkers
	stops  *stopTracker
	nodes  *nodes.Nodes
}

func NewServer(
	pool *pgxpool.Pool,
	cfg config.JobsConfig,
	n *nodes.Nodes,
	db *gorm.DB,
	log *logger.Logger,
	notifSvc *notification.Service,
	notifier *notification.Notifier,
	metricsReg *metrics.Registry,
	ingressAdapter ingress.Adapter,
	sched *scheduler.Scheduler,
	rec *reconciler.Reconciler,
	locks *rollout.Locks,
	bus *eventbus.Bus,
	secrets SecretResolver,
	env *secret.Store,
) (*Server, error) {
	workers := river.NewWorkers()

	svc := newServiceWorkers(db, n, ingressAdapter, log, notifSvc, notifier, sched, bus)
	svc.secrets = secrets
	svc.env = env
	svc.locks, svc.reconciler = locks, rec
	sys := newSystemWorkers(db, n, n.Local(), log, cfg, notifSvc, notifier, metricsReg, bus)

	river.AddWorker(workers, &DeployWorker{h: svc})
	river.AddWorker(workers, &RedeployWorker{h: svc})
	river.AddWorker(workers, &UpdateWorker{h: svc})
	river.AddWorker(workers, &DeleteWorker{h: svc})
	river.AddWorker(workers, &HealWorker{h: svc})
	river.AddWorker(workers, &RestartTickWorker{h: svc})
	river.AddWorker(workers, &ScheduledRestartWorker{h: svc})
	river.AddWorker(workers, &HealthCheckWorker{h: svc})
	river.AddWorker(workers, &AutoscaleWorker{h: svc})
	river.AddWorker(workers, &MetricsWorker{h: sys})
	river.AddWorker(workers, &RetentionWorker{h: sys})
	river.AddWorker(workers, &RuntimeCleanupWorker{h: sys})
	river.AddWorker(workers, &RuntimeHealthWorker{h: sys})
	river.AddWorker(workers, NewUpdateCheckWorker(rec))
	river.AddWorker(workers, NewWebhookWorker(db, svc.redeploy, svc.notifyUpdate))

	riverClient, err := river.NewClient(riverpgxv5.New(pool), &river.Config{
		Queues: map[string]river.QueueConfig{
			queueDefault:  {MaxWorkers: cfg.Concurrency},
			queueCritical: {MaxWorkers: cfg.Concurrency},
			queueLow:      {MaxWorkers: 2},
		},
		Workers:      workers,
		PeriodicJobs: buildPeriodicJobs(cfg),
		ErrorHandler: &riverErrorHandler{log: log, metrics: metricsReg},
	})
	if err != nil {
		return nil, fmt.Errorf("jobs: init river: %w", err)
	}

	return &Server{
		river:  riverClient,
		pool:   pool,
		cfg:    cfg,
		log:    log,
		svc:    svc,
		system: sys,
		stops:  newStopTracker(),
		nodes:  n,
	}, nil
}

func (s *Server) Run(ctx context.Context) error {
	if err := s.river.Start(ctx); err != nil {
		return fmt.Errorf("jobs: river start: %w", err)
	}
	go s.watchContainerEvents(ctx)
	s.log.Info("jobs", fmt.Sprintf("river job server started (runtime: %s)", s.system.rt.Type()))

	<-ctx.Done()
	s.log.Info("jobs", "jobs server stopping")

	stopCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return s.river.Stop(stopCtx)
}

func (s *Server) Client() *river.Client[pgx.Tx] {
	return s.river
}

func buildPeriodicJobs(cfg config.JobsConfig) []*river.PeriodicJob {
	return []*river.PeriodicJob{
		river.NewPeriodicJob(
			river.PeriodicInterval(restartTick),
			func() (river.JobArgs, *river.InsertOpts) { return RestartTickArgs{}, nil },
			nil,
		),
		river.NewPeriodicJob(
			river.PeriodicInterval(15*time.Second),
			func() (river.JobArgs, *river.InsertOpts) {
				return MetricsArgs{}, &river.InsertOpts{Queue: queueCritical}
			},
			&river.PeriodicJobOpts{RunOnStart: true},
		),
		river.NewPeriodicJob(
			river.PeriodicInterval(30*time.Second),
			func() (river.JobArgs, *river.InsertOpts) {
				return HealthCheckArgs{}, TickOpts(queueCritical)
			},
			nil,
		),
		river.NewPeriodicJob(
			river.PeriodicInterval(30*time.Second),
			func() (river.JobArgs, *river.InsertOpts) {
				return AutoscaleArgs{}, TickOpts(queueCritical)
			},
			nil,
		),
		river.NewPeriodicJob(
			river.PeriodicInterval(6*time.Hour),
			func() (river.JobArgs, *river.InsertOpts) {
				return UpdateCheckArgs{}, TickOpts(queueLow)
			},
			&river.PeriodicJobOpts{RunOnStart: true},
		),
		river.NewPeriodicJob(
			intervalFromCron(cfg.CleanupCron, 24*time.Hour),
			func() (river.JobArgs, *river.InsertOpts) {
				return RuntimeCleanupArgs{
					OlderThanHours:    cfg.CleanupOlderThan.Hours(),
					StoppedContainers: cfg.CleanupStoppedContainers,
					DanglingImages:    cfg.CleanupDanglingImages,
					UnusedVolumes:     cfg.CleanupUnusedVolumes,
					UnusedImages:      cfg.CleanupUnusedImages,
				}, &river.InsertOpts{Queue: queueLow}
			},
			nil,
		),
		river.NewPeriodicJob(
			intervalFromCron(cfg.LogRetentionCron, 24*time.Hour),
			func() (river.JobArgs, *river.InsertOpts) {
				return RetentionArgs{
					AuditRetentionDays:        cfg.AuditRetentionDays,
					NotificationRetentionDays: cfg.NotificationRetentionDays,
				}, &river.InsertOpts{Queue: queueLow}
			},
			nil,
		),
		river.NewPeriodicJob(
			intervalFromCron(cfg.HealthCheckCron, 2*time.Minute),
			func() (river.JobArgs, *river.InsertOpts) {
				return RuntimeHealthArgs{}, &river.InsertOpts{Queue: queueCritical}
			},
			nil,
		),
	}
}

func intervalFromCron(expr string, fallback time.Duration) river.PeriodicSchedule {
	switch expr {
	case "@hourly", "0 * * * *":
		return river.PeriodicInterval(time.Hour)
	case "@daily", "0 0 * * *":
		return river.PeriodicInterval(24 * time.Hour)
	case "@weekly", "0 0 * * 0":
		return river.PeriodicInterval(7 * 24 * time.Hour)
	case "@every 6h":
		return river.PeriodicInterval(6 * time.Hour)
	case "@every 12h":
		return river.PeriodicInterval(12 * time.Hour)
	case "@every 30m":
		return river.PeriodicInterval(30 * time.Minute)
	default:
		return river.PeriodicInterval(fallback)
	}
}

type riverErrorHandler struct {
	log     *logger.Logger
	metrics *metrics.Registry
}

func (h *riverErrorHandler) HandleError(ctx context.Context, job *rivertype.JobRow, err error) *river.ErrorHandlerResult {
	h.log.Error("jobs", fmt.Sprintf("job %s (id=%d) failed (attempt %d)", job.Kind, job.ID, job.Attempt), err)
	if h.metrics != nil {
		h.metrics.IncJobFailed(job.Kind, err)
	}
	return nil
}

func (h *riverErrorHandler) HandlePanic(ctx context.Context, job *rivertype.JobRow, panicVal any, trace string) *river.ErrorHandlerResult {
	h.log.Error("jobs", fmt.Sprintf("job %s (id=%d) panicked: %v\n%s", job.Kind, job.ID, panicVal, trace), nil)
	return nil
}
