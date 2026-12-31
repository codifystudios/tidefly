package manifest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/codifystudios/tidefly/internal/plane/git"
	"github.com/codifystudios/tidefly/internal/plane/infra/ingress"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/models"
	applogger "github.com/codifystudios/tidefly/internal/plane/platform/logger"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
	"gorm.io/gorm"
)

var (
	ErrNotFound        = errors.New("service not found")
	ErrAlreadyExists   = errors.New("service already exists")
	ErrInvalidManifest = errors.New("invalid manifest")
)

// Lokale River JobArgs — identische JSON-Felder wie jobs.DeployArgs,
// gleiche Kind() Strings → River Worker in jobs package pickt sie auf.
// Kein Import von jobs nötig → kein Zyklus.

const queueCritical = "critical"

type deployArgs struct {
	ServiceID    string   `json:"service_id"`
	ManifestJSON string   `json:"manifest_json,omitempty"`
	Image        string   `json:"image,omitempty"`
	ComposeYAML  string   `json:"compose_yaml,omitempty"`
	Dockerfile   string   `json:"dockerfile,omitempty"`
	GitURL       string   `json:"git_url,omitempty"`
	Name         string   `json:"name,omitempty"`
	StackName    string   `json:"stack_name,omitempty"`
	ProjectID    string   `json:"project_id,omitempty"`
	Domain       string   `json:"domain,omitempty"`
	Port         int      `json:"port,omitempty"`
	Expose       bool     `json:"expose,omitempty"`
	Protocol     string   `json:"protocol,omitempty"`
	Branch       string   `json:"branch,omitempty"`
	Replicas     int      `json:"replicas,omitempty"`
	Strategy     string   `json:"strategy,omitempty"`
	Env          []EnvVar `json:"env,omitempty"`
}

func (deployArgs) Kind() string { return "service:deploy" }

type redeployArgs struct {
	ServiceID     string `json:"service_id"`
	ImageOverride string `json:"image_override,omitempty"`
}

func (redeployArgs) Kind() string { return "service:redeploy" }

type updateArgs struct {
	ServiceID string        `json:"service_id"`
	Image     string        `json:"image,omitempty"`
	Domain    string        `json:"domain,omitempty"`
	Replicas  int           `json:"replicas,omitempty"`
	Env       []EnvVar      `json:"env"`
	Expose    *ExposeChange `json:"expose,omitempty"`
}

func (updateArgs) Kind() string { return "service:update" }

type deleteArgs struct {
	ServiceID string `json:"service_id"`
}

func (deleteArgs) Kind() string { return "service:delete" }

// DeployInput ist der HTTP-seitige Input-Type (von manifest.go benutzt).
type DeployInput struct {
	ManifestJSON     string `json:"manifest_json,omitempty"`
	Image            string `json:"image,omitempty"`
	Manifest         string `json:"manifest,omitempty" maxLength:"262144" doc:"tidefly.yaml, as YAML or JSON"`
	ComposeYAML      string `json:"compose,omitempty"`
	Dockerfile       string `json:"dockerfile,omitempty"`
	GitURL           string `json:"git_url,omitempty"`
	Name             string `json:"name,omitempty"`
	StackName        string `json:"stack_name,omitempty"`
	ProjectID        string `json:"project_id,omitempty"`
	Domain           string `json:"domain,omitempty"`
	Port             int    `json:"port,omitempty"`
	Expose           bool   `json:"expose,omitempty"`
	Protocol         string `json:"protocol,omitempty" enum:"http,tcp,mysql" doc:"Of an exposed service from image, git_url or dockerfile."`
	Branch           string `json:"branch,omitempty"`
	GitIntegrationID string `json:"git_integration_id,omitempty"`
	Replicas         int    `json:"replicas,omitempty"`
	Strategy         string `json:"strategy,omitempty"`
	// Env goes with image, git_url and dockerfile, a manifest names its own.
	Env []EnvVar `json:"env,omitempty"`
}

type CreateResult struct {
	Service *models.Service
	URL     string
}

type UpdateRequest struct {
	Image    string
	Env      []EnvVar
	Replicas int
	Domain   string
}

type RuntimeView struct {
	Status       string  `json:"status"`
	Replicas     int     `json:"replicas"`
	CPUPercent   float64 `json:"cpu_percent"`
	MemPercent   float64 `json:"mem_percent"`
	RestartCount int     `json:"restart_count,omitempty"`
}

type DriftView struct {
	HasDrift     bool `json:"has_drift"`
	ReplicaDrift bool `json:"replica_drift,omitempty"`
	NotRunning   bool `json:"not_running,omitempty"`
}

// Nodes gives the runtime of the server a service runs on.
type Nodes interface {
	Runtime(ctx context.Context, workerID string) (runtime.Runtime, error)
}

// A list of services must not wait long for a worker that hangs.
const viewTimeout = 5 * time.Second

type Manager struct {
	db      *gorm.DB
	queue   *river.Client[pgx.Tx]
	log     *applogger.Logger
	gitSvc  *git.Service
	nodes   Nodes
	ingress ingress.Adapter
}

func NewManager(
	db *gorm.DB,
	q *river.Client[pgx.Tx],
	log *applogger.Logger,
	gitSvc *git.Service,
	nodes Nodes,
	ingressAdapter ingress.Adapter,
) *Manager {
	return &Manager{db: db, queue: q, log: log, gitSvc: gitSvc, nodes: nodes, ingress: ingressAdapter}
}

// Views builds views and asks each server for its containers once.
type Views struct {
	m      *Manager
	listed map[string][]runtime.Container
	failed map[string]bool
}

func (m *Manager) Views() *Views {
	return &Views{m: m, listed: map[string][]runtime.Container{}, failed: map[string]bool{}}
}

func (v *Views) containers(ctx context.Context, workerID string) ([]runtime.Container, bool) {
	if list, ok := v.listed[workerID]; ok {
		return list, true
	}
	if v.failed[workerID] {
		return nil, false
	}
	ctx, cancel := context.WithTimeout(ctx, viewTimeout)
	defer cancel()
	rt, err := v.m.nodes.Runtime(ctx, workerID)
	if err == nil {
		var list []runtime.Container
		if list, err = rt.ListContainers(ctx, true); err == nil {
			v.listed[workerID] = list
			return list, true
		}
	}
	v.failed[workerID] = true
	return nil, false
}

func (v *Views) Build(ctx context.Context, svc *models.Service) (rv *RuntimeView, dv *DriftView) {
	containers, ok := v.containers(ctx, svc.WorkerID)
	if !ok {
		return nil, nil
	}
	var running int
	for _, ct := range containers {
		if ct.Labels["tidefly.service"] != svc.Name {
			continue
		}
		running++
		if rv == nil {
			rv = &RuntimeView{Status: string(ct.Status)}
		}
		rv.Replicas = running
	}
	// Without a manifest, or with one that does not resolve, one container is expected.
	var scaling ResolvedScaling
	var raw ServiceManifest
	if err := json.Unmarshal([]byte(svc.ManifestJSON), &raw); err == nil {
		if resolved, err := Resolve(&raw); err == nil {
			scaling = resolved.Scaling
		}
	}
	lowest, highest := ReplicaRange(scaling)
	notRunning := rv == nil || rv.Status != string(runtime.StatusRunning)
	replicaDrift := rv != nil && (rv.Replicas < lowest || rv.Replicas > highest)
	dv = &DriftView{NotRunning: notRunning, ReplicaDrift: replicaDrift, HasDrift: notRunning || replicaDrift}
	return rv, dv
}

func (m *Manager) List() ([]models.Service, error) {
	var services []models.Service
	if err := m.db.Where("manifest_service = ?", true).Find(&services).Error; err != nil {
		return nil, fmt.Errorf("list manifest: %w", err)
	}
	return services, nil
}

func (m *Manager) Get(id string) (*models.Service, error) {
	var svc models.Service
	if err := m.db.Where("id = ? AND manifest_service = ?", id, true).First(&svc).Error; err != nil {
		return nil, ErrNotFound
	}
	return &svc, nil
}

func (m *Manager) Create(ctx context.Context, input DeployInput) (*CreateResult, error) {
	name, err := createName(input)
	if err != nil {
		return nil, err
	}
	if input.ManifestJSON == "" && input.Image == "" && input.ComposeYAML == "" && input.Dockerfile == "" && input.GitURL == "" {
		return nil, fmt.Errorf("%w: provide image, compose, dockerfile, or git_url", ErrInvalidManifest)
	}
	var count int64
	m.db.Model(&models.Service{}).Where("name = ? AND manifest_service = ?", name, true).Count(&count)
	if count > 0 {
		return nil, ErrAlreadyExists
	}
	svc := &models.Service{
		ID: uuid.New(), Name: name,
		Status: models.ServiceStatusDeploying, ManifestService: true, ProjectID: input.ProjectID,
		GitIntegrationID: input.GitIntegrationID,
	}
	if err := m.db.Create(svc).Error; err != nil {
		return nil, fmt.Errorf("persist service: %w", err)
	}
	if _, err := m.queue.Insert(ctx, deployArgs{
		ServiceID: svc.ID.String(), ManifestJSON: input.ManifestJSON, Image: input.Image,
		ComposeYAML: input.ComposeYAML, Dockerfile: input.Dockerfile, GitURL: input.GitURL,
		Name: input.Name, StackName: input.StackName, ProjectID: input.ProjectID,
		Domain: input.Domain, Port: input.Port, Expose: input.Expose, Protocol: input.Protocol,
		Branch:   input.Branch,
		Replicas: input.Replicas, Strategy: input.Strategy, Env: input.Env,
	}, &river.InsertOpts{Queue: queueCritical}); err != nil {
		m.db.Delete(svc)
		return nil, fmt.Errorf("enqueue deploy: %w", err)
	}
	return &CreateResult{Service: svc}, nil
}

func (m *Manager) Update(ctx context.Context, id string, req UpdateRequest) (*models.Service, error) {
	svc, err := m.Get(id)
	if err != nil {
		return nil, err
	}
	if _, err := m.queue.Insert(ctx, updateArgs{ServiceID: id, Image: req.Image, Domain: req.Domain, Replicas: req.Replicas, Env: req.Env},
		// Never repeated: a later update may have run by then.
		&river.InsertOpts{Queue: queueCritical, MaxAttempts: 1}); err != nil {
		return nil, fmt.Errorf("enqueue update: %w", err)
	}
	svc.Status = models.ServiceStatusDeploying
	return svc, nil
}

// SetExpose queues the opening or closing of a service.
func (m *Manager) SetExpose(ctx context.Context, id string, change ExposeChange) (*models.Service, error) {
	svc, err := m.Get(id)
	if err != nil {
		return nil, err
	}
	if _, err := m.queue.Insert(ctx, updateArgs{ServiceID: id, Expose: &change},
		&river.InsertOpts{Queue: queueCritical, MaxAttempts: 1}); err != nil {
		return nil, fmt.Errorf("enqueue expose: %w", err)
	}
	return svc, nil
}

func (m *Manager) Delete(ctx context.Context, id string) error {
	svc, err := m.Get(id)
	if err != nil {
		return err
	}
	m.db.Model(svc).Update("status", models.ServiceStatusStopped)
	_, err = m.queue.Insert(ctx, deleteArgs{ServiceID: id}, &river.InsertOpts{Queue: queueCritical})
	return err
}

func (m *Manager) Redeploy(ctx context.Context, id, imageOverride string) (*models.Service, error) {
	svc, err := m.Get(id)
	if err != nil {
		return nil, err
	}
	m.db.Model(svc).Update("status", models.ServiceStatusDeploying)
	if _, err := m.queue.Insert(ctx, redeployArgs{ServiceID: id, ImageOverride: imageOverride},
		redeployOpts(imageOverride)); err != nil {
		return nil, fmt.Errorf("enqueue redeploy: %w", err)
	}
	return svc, nil
}

// redeployOpts tries a redeploy with a given image once, as an update.
func redeployOpts(imageOverride string) *river.InsertOpts {
	opts := &river.InsertOpts{Queue: queueCritical}
	if imageOverride != "" {
		opts.MaxAttempts = 1
	}
	return opts
}
