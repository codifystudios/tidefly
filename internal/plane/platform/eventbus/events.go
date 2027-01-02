package eventbus

import (
	"time"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/platform/metrics"
)

// Topic constants
const (
	TopicContainers    = "containers"
	TopicImages        = "images"
	TopicNetworks      = "networks"
	TopicVolumes       = "volumes"
	TopicServices      = "manifest"
	TopicDeploy        = "deploy"
	TopicWorkers       = "workers"
	TopicGit           = "git"
	TopicNotifications = "notifications"
	TopicMetrics       = "metrics"
)

// Event type constants
const (
	// EventContainerUpdated Containers
	EventContainerUpdated = "container.updated"
	EventContainerDeleted = "container.deleted"

	// EventImageDeleted Images
	EventImageDeleted = "image.deleted"

	// EventNetworkDeleted Networks
	EventNetworkDeleted = "network.deleted"

	// EventVolumeDeleted Volumes
	EventVolumeDeleted = "volume.deleted"

	// EventServiceCreated Services
	EventServiceCreated = "service.created"
	EventServiceUpdated = "service.updated"
	EventServiceDeleted = "service.deleted"

	// EventDeployProgress Deploy
	EventDeployProgress = "deploy.progress"
	EventDeployDone     = "deploy.done"
	EventDeployFailed   = "deploy.failed"
	// EventWorkerUpdated Workers
	EventWorkerUpdated = "worker.updated"

	// EventGitIntegrationCreated Git
	EventGitIntegrationCreated = "git.integration.created"
	EventGitIntegrationDeleted = "git.integration.deleted"

	// EventNotificationCreated Notifications
	EventNotificationCreated = "notification.created"

	// EventSystemMetrics Metrics
	EventSystemMetrics = "system.metrics"
)

// MetricsEvent carries one measurement to the dashboard.
func MetricsEvent(s metrics.Sample) Event {
	return Event{
		Type:  EventSystemMetrics,
		Topic: TopicMetrics,
		Payload: SystemMetricsPayload{
			At:         s.At,
			CPUPercent: s.CPUPercent,
			MemPercent: s.MemPercent,
			DiskUsed:   s.DiskUsedMB,
			DiskTotal:  s.DiskTotalMB,
		},
	}
}

// RuntimeEvent tells the dashboard what the runtime reports about a container.
// It is false for reports that say nothing about its state yet.
func RuntimeEvent(e runtime.ContainerEvent) (Event, bool) {
	switch e.Type {
	case runtime.EventKill, runtime.EventRestart, runtime.EventOOM:
		return Event{}, false
	case runtime.EventDestroy:
		return Event{
			Type: EventContainerDeleted, Topic: TopicContainers,
			Payload: ContainerDeletedPayload{ID: e.ContainerID},
		}, true
	default:
		return Event{
			Type: EventContainerUpdated, Topic: TopicContainers,
			Payload: ContainerUpdatedPayload{
				ID: e.ContainerID, Name: e.Name, Status: string(e.Status), State: string(e.Status),
			},
		}, true
	}
}

// Event is the envelope sent over WebSocket to all subscribed clients.
type Event struct {
	Type      string `json:"type"`
	Topic     string `json:"topic"`
	ProjectID string `json:"project_id,omitempty"`
	Payload   any    `json:"payload"`
}

// ── Payloads ──────────────────────────────────────────────────────────────────

type ContainerUpdatedPayload struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status"`
	State  string `json:"state"`
}

type ContainerDeletedPayload struct {
	ID string `json:"id"`
}

type ImageDeletedPayload struct {
	ID string `json:"id"`
}

type NetworkDeletedPayload struct {
	ID string `json:"id"`
}

type VolumeDeletedPayload struct {
	Name string `json:"name"`
}

type ServicePayload struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	ProjectID string `json:"project_id"`
}

type DeployProgressPayload struct {
	ProjectID string `json:"project_id,omitempty"`
	DeployID  string `json:"deploy_id"`
	ServiceID string `json:"service_id"`
	Step      string `json:"step"`
	Progress  int    `json:"progress"` // 0-100
	Message   string `json:"message,omitempty"`
}

type DeployDonePayload struct {
	ProjectID string `json:"project_id,omitempty"`
	DeployID  string `json:"deploy_id"`
	ServiceID string `json:"service_id"`
}

type DeployFailedPayload struct {
	ProjectID string `json:"project_id,omitempty"`
	DeployID  string `json:"deploy_id"`
	ServiceID string `json:"service_id"`
	Error     string `json:"error"`
}

type WorkerUpdatedPayload struct {
	ID             string  `json:"id"`
	Name           string  `json:"name"`
	Status         string  `json:"status"`
	CPUPercent     float64 `json:"cpu_percent"`
	MemPercent     float64 `json:"mem_percent"`
	ContainerCount int32   `json:"container_count"`
}

type GitIntegrationPayload struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type SystemMetricsPayload struct {
	// When it was measured: a client that reconnects gets it again.
	At         time.Time `json:"at"`
	CPUPercent float64   `json:"cpu_percent"`
	MemPercent float64   `json:"mem_percent"`
	DiskUsed   int64     `json:"disk_used"`
	DiskTotal  int64     `json:"disk_total"`
}
