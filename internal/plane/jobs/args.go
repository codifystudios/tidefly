package jobs

import (
	"github.com/codifystudios/tidefly/internal/plane/manifest"
)

type DeployArgs struct {
	ServiceID    string `json:"service_id"`
	ManifestJSON string `json:"manifest_json,omitempty"`
	Image        string `json:"image,omitempty"`
	ComposeYAML  string `json:"compose_yaml,omitempty"`
	Dockerfile   string `json:"dockerfile,omitempty"`
	GitURL       string `json:"git_url,omitempty"`
	Name         string `json:"name,omitempty"`
	StackName    string `json:"stack_name,omitempty"`
	ProjectID    string `json:"project_id,omitempty"`
	Domain       string `json:"domain,omitempty"`
	Port         int    `json:"port,omitempty"`
	Expose       bool   `json:"expose,omitempty"`
	Protocol     string `json:"protocol,omitempty"`
	Branch       string `json:"branch,omitempty"`
	Replicas     int    `json:"replicas,omitempty"`
	Strategy     string `json:"strategy,omitempty"`
	// Env of a service made from an image, a repository or a Dockerfile.
	Env []manifest.EnvVar `json:"env,omitempty"`
}

func (DeployArgs) Kind() string { return "service:deploy" }

type RedeployArgs struct {
	ServiceID     string `json:"service_id"`
	ImageOverride string `json:"image_override,omitempty"`
}

func (RedeployArgs) Kind() string { return "service:redeploy" }

type UpdateArgs struct {
	ServiceID string `json:"service_id"`
	Image     string `json:"image,omitempty"`
	Domain    string `json:"domain,omitempty"`
	// nil leaves the variables, an empty list removes them.
	Env      []manifest.EnvVar `json:"env"`
	Replicas int               `json:"replicas,omitempty"`
	// Expose opens or closes the service, and then nothing else changes.
	Expose *manifest.ExposeChange `json:"expose,omitempty"`
}

func (UpdateArgs) Kind() string { return "service:update" }

type DeleteArgs struct {
	ServiceID string `json:"service_id"`
}

func (DeleteArgs) Kind() string { return "service:delete" }

type HealArgs struct {
	ServiceName string `json:"service_name"`
	ContainerID string `json:"container_id"`
	Reason      string `json:"reason"`
	// WorkerID is the server the container died on, empty for the plane.
	WorkerID string `json:"worker_id,omitempty"`
}

func (HealArgs) Kind() string { return "service:heal" }

type HealthCheckArgs struct{}

func (HealthCheckArgs) Kind() string { return "service:healthcheck" }

type AutoscaleArgs struct{}

func (AutoscaleArgs) Kind() string { return "service:autoscale" }
