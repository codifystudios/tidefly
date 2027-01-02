package jobs

import (
	"context"
	"fmt"

	"gorm.io/gorm"

	"github.com/codifystudios/tidefly/internal/plane/converter"
	"github.com/codifystudios/tidefly/internal/plane/infra/ingress"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/models"
	"github.com/codifystudios/tidefly/internal/plane/nodes"
	"github.com/codifystudios/tidefly/internal/plane/notification"
	"github.com/codifystudios/tidefly/internal/plane/platform/eventbus"
	"github.com/codifystudios/tidefly/internal/plane/reconciler"
	"github.com/codifystudios/tidefly/internal/plane/rollout"
	"github.com/codifystudios/tidefly/internal/plane/scheduler"
	"github.com/codifystudios/tidefly/internal/plane/secret"
)

type ServiceWorkers struct {
	locks      *rollout.Locks
	reconciler *reconciler.Reconciler

	db           *gorm.DB
	nodes        *nodes.Nodes
	ingress      ingress.Adapter
	log          serviceLogger
	scheduler    *scheduler.Scheduler
	notifSvc     *notification.Service
	notifier     *notification.Notifier
	scaleHistory *scaleTracker
	bus          *eventbus.Bus
	secrets      SecretResolver
	// env fills the secrets of projects into containers.
	env *secret.Store
}

type serviceLogger interface {
	Info(string, string, ...any)
	Warn(string, string, ...any)
	Warnw(string, string, ...any)
	Error(string, string, error, ...any)
	ContainerEvent(string, string, string, string, string)
}

func newServiceWorkers(
	db *gorm.DB,
	n *nodes.Nodes,
	ing ingress.Adapter,
	log serviceLogger,
	notifSvc *notification.Service,
	notifier *notification.Notifier,
	sched *scheduler.Scheduler,
	bus *eventbus.Bus,
) *ServiceWorkers {
	return &ServiceWorkers{
		db:           db,
		nodes:        n,
		ingress:      ing,
		log:          log,
		scheduler:    sched,
		notifSvc:     notifSvc,
		notifier:     notifier,
		scaleHistory: &scaleTracker{m: make(map[string]scaleEntry)},
		bus:          bus,
	}
}

// colLastError is the column that holds why a job failed.
const (
	colLastError = "last_error"
	colManifest  = "manifest_json"
	colPublicURL = "public_url"
)

func (h *ServiceWorkers) markFailed(svc *models.Service, err error) {
	h.db.Model(svc).Updates(map[string]any{
		"status":     models.ServiceStatusFailed,
		colLastError: err.Error(),
	})
	if h.bus != nil {
		h.bus.Publish(eventbus.Event{
			Type:      eventbus.EventDeployFailed,
			Topic:     eventbus.TopicDeploy,
			ProjectID: svc.ProjectID,
			Payload: eventbus.DeployFailedPayload{
				DeployID:  svc.ID.String(),
				ServiceID: svc.ID.String(),
				Error:     err.Error(),
			},
		})
	}
}

// runtimeOf is the runtime of the server the service runs on.
func (h *ServiceWorkers) runtimeOf(ctx context.Context, svc *models.Service) (runtime.Runtime, error) {
	return h.nodes.Runtime(ctx, svc.WorkerID)
}

func (h *ServiceWorkers) buildImage(ctx context.Context, rt runtime.Runtime, result *converter.Result) error {
	opts := runtime.BuildOptions{Dockerfile: result.DockerfilePath, Target: result.Target, Args: result.BuildArgs}
	switch {
	case result.BuildContext != nil:
		return rt.BuildImageFromContext(ctx, result.BuildTag, opts, result.BuildContext)
	case result.InlineDockerfile != "":
		return rt.BuildImage(ctx, result.BuildTag, result.InlineDockerfile, opts)
	default:
		return fmt.Errorf("no build context or dockerfile")
	}
}

// finishDeploy runs the side effects common to both the local and
// worker-hosted success paths: notification + event bus.
func (h *ServiceWorkers) finishDeploy(ctx context.Context, svc *models.Service, publicURL, deployID string) {
	if h.notifier != nil {
		var settings models.SystemSettings
		if err := h.db.WithContext(ctx).First(&settings).Error; err == nil &&
			settings.ExternalNotificationsEnabled && settings.NotifyOnDeploy {
			h.notifier.Send(ctx, notification.Event{
				Title:   fmt.Sprintf("[Deploy] %s", svc.Name),
				Message: fmt.Sprintf("Service %q successfully deployed (url: %s)", svc.Name, publicURL),
				Level:   "info",
			})
		}
	}

	if h.bus != nil {
		h.bus.Publish(eventbus.Event{
			Type:      eventbus.EventDeployDone,
			Topic:     eventbus.TopicDeploy,
			ProjectID: svc.ProjectID,
			Payload: eventbus.DeployDonePayload{
				DeployID:  deployID,
				ServiceID: svc.ID.String(),
			},
		})
		h.bus.Publish(eventbus.Event{
			Type:      eventbus.EventServiceCreated,
			Topic:     eventbus.TopicServices,
			ProjectID: svc.ProjectID,
			Payload: eventbus.ServicePayload{
				ID:        svc.ID.String(),
				Name:      svc.Name,
				ProjectID: svc.ProjectID,
			},
		})
	}
}
