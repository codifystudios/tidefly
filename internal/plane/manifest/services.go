package manifest

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"strings"

	"github.com/codifystudios/tidefly/internal/plane/models"
	applogger "github.com/codifystudios/tidefly/internal/plane/platform/logger"
)

type serviceView struct {
	Service models.Service `json:"service"`
	Runtime *RuntimeView   `json:"runtime,omitempty"`
	Drift   *DriftView     `json:"drift,omitempty"`
	// Database is set for a database that is opened or still being closed.
	Database *DatabaseAccess `json:"database,omitempty"`
}

// ── List ──────────────────────────────────────────────────────────────────────

type listOutput struct {
	Body []serviceView
}

func (h *Handler) list(ctx context.Context, _ *struct{}) (*listOutput, error) {
	services, err := h.mgr.List()
	if err != nil {
		return nil, err
	}
	allowed, err := h.reachable(ctx)
	if err != nil {
		return nil, err
	}
	views := make([]serviceView, 0, len(services))
	builder := h.mgr.Views()
	for i := range services {
		if !allowed(services[i].ProjectID) {
			continue
		}
		rt, drift := builder.Build(ctx, &services[i])
		views = append(views, serviceView{Service: services[i], Runtime: rt, Drift: drift})
	}
	return &listOutput{Body: views}, nil
}

// ── Get ───────────────────────────────────────────────────────────────────────

type getInput struct {
	ID string `path:"id" format:"uuid"`
}

type getOutput struct {
	Body serviceView
}

func (h *Handler) get(ctx context.Context, input *getInput) (*getOutput, error) {
	svc, err := h.load(ctx, input.ID)
	if err != nil {
		return nil, err
	}
	rt, drift := h.mgr.Views().Build(ctx, svc)
	view := serviceView{Service: *svc, Runtime: rt, Drift: drift}
	if h.databases != nil {
		if a := h.databases.Access(svc.ID.String()); a.State != AccessClosed {
			view.Database = &a
		}
	}
	return &getOutput{Body: view}, nil
}

// ── Create ────────────────────────────────────────────────────────────────────

type serviceCreateInput struct {
	Body DeployInput
}

type createOutput struct {
	Body struct {
		Service *models.Service `json:"service"`
		URL     string          `json:"url,omitempty"`
	}
}

func (h *Handler) create(ctx context.Context, input *serviceCreateInput) (*createOutput, error) {
	if err := h.authorizeDeploy(ctx, input.Body.ProjectID, input.Body.GitIntegrationID); err != nil {
		return nil, err
	}
	// Only what a user wrote is read strictly; templates come as they are.
	if text := cmp.Or(input.Body.Manifest, input.Body.ManifestJSON); text != "" {
		if input.Body.Manifest != "" && input.Body.ManifestJSON != "" {
			return nil, huma400("give manifest or manifest_json, not both")
		}
		normalized, err := Normalize([]byte(text))
		if err != nil {
			return nil, huma400(err.Error())
		}
		input.Body.ManifestJSON = normalized
		var m ServiceManifest
		if err := json.Unmarshal([]byte(normalized), &m); err == nil {
			if err := h.checkSecrets(ctx, input.Body.ProjectID, m.Spec.Container.Env); err != nil {
				return nil, err
			}
			if m.Spec.Expose != nil {
				if err := h.refuseAllow(ctx, m.Spec.Expose.Allow); err != nil {
					return nil, err
				}
			}
		}
	}
	if err := h.checkComposeSecrets(ctx, input.Body); err != nil {
		return nil, err
	}
	if input.Body.GitURL != "" {
		if err := CheckGitURL(input.Body.GitURL); err != nil {
			return nil, huma400(err.Error())
		}
	}
	if err := CheckDeployEnv(input.Body); err != nil {
		return nil, huma400(err.Error())
	}
	if err := h.checkSecrets(ctx, input.Body.ProjectID, input.Body.Env); err != nil {
		return nil, err
	}
	if err := h.expose(ctx, &input.Body); err != nil {
		return nil, err
	}
	result, err := h.mgr.Create(ctx, input.Body)
	if err != nil {
		h.log.Audit(ctx, applogger.AuditEntry{
			Action:     applogger.AuditContainerDeploy,
			ResourceID: input.Body.Name,
			Success:    false,
			Details:    fmt.Sprintf("service=%s error=%s", input.Body.Name, err.Error()),
		})
		if errors.Is(err, ErrAlreadyExists) {
			return nil, huma409("service already exists")
		}
		if errors.Is(err, ErrInvalidManifest) {
			return nil, huma400(err.Error())
		}
		return nil, err
	}
	h.log.Audit(ctx, applogger.AuditEntry{
		Action:     applogger.AuditContainerDeploy,
		ResourceID: input.Body.Name,
		Success:    true,
		Details:    fmt.Sprintf("service=%s url=%s", input.Body.Name, result.URL),
	})
	out := &createOutput{}
	out.Body.Service = result.Service
	out.Body.URL = result.URL
	return out, nil
}

// expose completes an exposed service from image, git_url or dockerfile: it gets
// a name under the base domain if it has none. A manifest and a Compose file
// name their own.
func (h *Handler) expose(ctx context.Context, in *DeployInput) error {
	if !in.Expose || in.ManifestJSON != "" || in.ComposeYAML != "" {
		return nil
	}
	if in.Domain == "" {
		if name, err := createName(*in); err == nil {
			in.Domain = h.baseDomain.name(ctx, name)
		}
	}
	if in.Protocol != ProtocolTCP && in.Protocol != ProtocolMySQL {
		return nil
	}
	if in.Domain == "" {
		return huma400("a domain is required: give one or set the base domain in the settings")
	}
	return nil
}

// ── Create From Template ──────────────────────────────────────────────────────

type createFromTemplateInput struct {
	Body struct {
		Slug      string            `json:"slug"       required:"true"`
		Version   string            `json:"version,omitempty"`
		Fields    map[string]string `json:"fields"     required:"true"`
		ProjectID string            `json:"project_id" format:"uuid"`
		Expose    bool              `json:"expose,omitempty"`
		Domain    string            `json:"domain,omitempty" maxLength:"253"`
	}
}

type createFromTemplateOutput struct {
	Body struct {
		Service     *models.Service   `json:"service"`
		URL         string            `json:"url,omitempty"`
		Credentials map[string]string `json:"credentials,omitempty"`
	}
}

func (h *Handler) createFromTemplate(ctx context.Context, input *createFromTemplateInput) (*createFromTemplateOutput, error) {
	if err := h.authorizeDeploy(ctx, input.Body.ProjectID, ""); err != nil {
		return nil, err
	}
	if h.templateLd == nil {
		return nil, huma400("template loader not available")
	}
	tmpl, err := h.templateLd.Get(input.Body.Slug)
	if err != nil {
		return nil, huma404(fmt.Sprintf("template %q not found", input.Body.Slug))
	}
	version := input.Body.Version
	if version == "" {
		version = tmpl.DefaultVersion
	}
	fields := maps.Clone(input.Body.Fields)
	if input.Body.Domain != "" {
		if fields == nil {
			fields = map[string]string{}
		}
		fields["domain"] = input.Body.Domain
	}
	if input.Body.Expose && fields["domain"] == "" {
		if name := h.baseDomain.name(ctx, fields["service_name"]); name != "" {
			if fields == nil {
				fields = map[string]string{}
			}
			fields["domain"] = name
		}
	}
	resolved, err := tmpl.Resolve(fields, version, input.Body.Expose)
	if err != nil {
		return nil, huma400(fmt.Sprintf("resolve template: %s", err.Error()))
	}

	deployArgs := DeployInput{
		ManifestJSON: resolved.ManifestJSON,
		ProjectID:    input.Body.ProjectID,
	}
	result, err := h.mgr.Create(ctx, deployArgs)
	if err != nil {
		h.log.Audit(ctx, applogger.AuditEntry{
			Action:     applogger.AuditContainerDeploy,
			ResourceID: input.Body.Slug,
			Success:    false,
			Details:    fmt.Sprintf("template=%s error=%s", input.Body.Slug, err.Error()),
		})
		if errors.Is(err, ErrAlreadyExists) {
			return nil, huma409("service already exists")
		}
		if errors.Is(err, ErrInvalidManifest) {
			return nil, huma400(err.Error())
		}
		return nil, err
	}
	h.log.Audit(ctx, applogger.AuditEntry{
		Action:     applogger.AuditContainerDeploy,
		ResourceID: input.Body.Slug,
		Success:    true,
		Details:    fmt.Sprintf("template=%s service=%s", input.Body.Slug, result.Service.Name),
	})
	out := &createFromTemplateOutput{}
	out.Body.Service = result.Service
	out.Body.URL = result.URL
	out.Body.Credentials = resolved.Credentials
	return out, nil
}

// ── Update ────────────────────────────────────────────────────────────────────

type serviceUpdateInput struct {
	ID   string `path:"id" format:"uuid"`
	Body struct {
		Image    string   `json:"image,omitempty"    maxLength:"512"`
		Env      []EnvVar `json:"env,omitempty" doc:"Replaces all variables; left out they stay"`
		Replicas int      `json:"replicas,omitempty" minimum:"1" maximum:"20"`
		Domain   string   `json:"domain,omitempty"   maxLength:"253"`
	}
}

type updateOutput struct {
	Body *models.Service
}

func (h *Handler) update(ctx context.Context, input *serviceUpdateInput) (*updateOutput, error) {
	current, err := h.load(ctx, input.ID)
	if err != nil {
		return nil, err
	}
	if err := checkEnv(input.Body.Env); err != nil {
		return nil, huma400(err.Error())
	}
	if err := h.checkSecrets(ctx, current.ProjectID, input.Body.Env); err != nil {
		return nil, err
	}
	svc, err := h.mgr.Update(ctx, input.ID, UpdateRequest{
		Image:    input.Body.Image,
		Env:      input.Body.Env,
		Replicas: input.Body.Replicas,
		Domain:   input.Body.Domain,
	})
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, huma404("service not found")
		}
		return nil, err
	}
	return &updateOutput{Body: svc}, nil
}

// ── Delete ────────────────────────────────────────────────────────────────────

type deleteInput struct {
	ID string `path:"id" format:"uuid"`
}

func (h *Handler) delete(ctx context.Context, input *deleteInput) (*struct{}, error) {
	if _, err := h.load(ctx, input.ID); err != nil {
		return nil, err
	}
	err := h.mgr.Delete(ctx, input.ID)
	h.log.Audit(ctx, applogger.AuditEntry{
		Action:     applogger.AuditContainerDelete,
		ResourceID: input.ID,
		Success:    err == nil,
		Details:    "service destroy",
	})
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, huma404("service not found")
		}
		return nil, err
	}
	return nil, nil
}

// ── Redeploy ──────────────────────────────────────────────────────────────────

type redeployInput struct {
	ID   string `path:"id" format:"uuid"`
	Body struct {
		Image string `json:"image,omitempty" maxLength:"512"`
	}
}

type redeployOutput struct {
	Body *models.Service
}

func (h *Handler) redeploy(ctx context.Context, input *redeployInput) (*redeployOutput, error) {
	if _, err := h.load(ctx, input.ID); err != nil {
		return nil, err
	}
	svc, err := h.mgr.Redeploy(ctx, input.ID, input.Body.Image)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, huma404("service not found")
		}
		return nil, err
	}
	return &redeployOutput{Body: svc}, nil
}

// ── helpers ───────────────────────────────────────────────────────────────────

// checkSecrets answers a reference to an unknown secret before a job is queued.
// checkComposeSecrets covers a Compose file sent as such or as a stack
// manifest. One from a repository is checked by its job.
func (h *Handler) checkComposeSecrets(ctx context.Context, in DeployInput) error {
	content := in.ComposeYAML
	if in.ManifestJSON != "" {
		var stack StackManifest
		if err := json.Unmarshal([]byte(in.ManifestJSON), &stack); err != nil || stack.Kind != kindStack {
			return nil
		}
		content = stack.Spec.Compose
	}
	refs, err := ComposeSecrets(content)
	if err != nil {
		return huma400(err.Error())
	}
	return h.checkSecrets(ctx, in.ProjectID, refs)
}

func (h *Handler) checkSecrets(ctx context.Context, projectID string, env []EnvVar) error {
	err := CheckSecrets(ctx, h.db, projectID, env)
	if errors.Is(err, ErrInvalidManifest) {
		return huma400(err.Error())
	}
	return err
}

type exposeInput struct {
	ID   string `path:"id" format:"uuid"`
	Body ExposeChange
}

// setExpose opens or closes a deployed service. What can be refused is refused
// here, so that nobody has to look for it in the state of the service.
func (h *Handler) setExpose(ctx context.Context, input *exposeInput) (*updateOutput, error) {
	svc, err := h.load(ctx, input.ID)
	if err != nil {
		return nil, err
	}
	change := input.Body
	if change.Enabled {
		if change, err = h.completeExpose(ctx, svc, change); err != nil {
			return nil, err
		}
	}
	updated, err := h.mgr.SetExpose(ctx, input.ID, change)
	h.log.Audit(ctx, applogger.AuditEntry{
		Action:     applogger.AuditContainerDeploy,
		ResourceID: svc.Name,
		Success:    err == nil,
		Details: fmt.Sprintf("service=%s expose=%t domain=%s allow=%s",
			svc.Name, change.Enabled, change.Domain, strings.Join(change.Allow, ",")),
	})
	if err != nil {
		return nil, err
	}
	return &updateOutput{Body: updated}, nil
}

// completeExpose fills the domain of an opening and claims it.
func (h *Handler) completeExpose(
	ctx context.Context, svc *models.Service, change ExposeChange,
) (_ ExposeChange, err error) {
	if svc.Status == models.ServiceStatusStopped {
		return change, huma409("start the service before exposing it")
	}
	var m ServiceManifest
	if err := json.Unmarshal([]byte(svc.ManifestJSON), &m); err != nil {
		return change, huma409("the service has no manifest to change")
	}
	if change.Allow != nil {
		if change.Allow, err = CheckAllow(change.Allow); err != nil {
			return change, huma400(err.Error())
		}
	}
	m.OpenExpose(change)
	// Also a list that comes back from the label of a closed service.
	if m.Spec.Expose.Allow, err = CheckAllow(m.Spec.Expose.Allow); err != nil {
		return change, huma400(err.Error())
	}
	if err := h.refuseAllow(ctx, m.Spec.Expose.Allow); err != nil {
		return change, err
	}
	if m.Spec.Expose.Protocol == ProtocolMySQL && h.databases != nil {
		if why := h.databases.Refusal(svc); why != "" {
			return change, huma409(why)
		}
	}
	if m.Spec.Expose.Domain == "" {
		m.Spec.Expose.Domain = h.baseDomain.name(ctx, svc.Name)
	}
	change.Domain = m.Spec.Expose.Host()
	if change.Domain == "" {
		return change, huma400("a domain is required: give one or set the base domain in the settings")
	}
	if err := ClaimDomain(ctx, h.db, svc.ID, change.Domain); err != nil {
		if errors.Is(err, ErrDomainRefused) {
			return change, huma409(err.Error())
		}
		return change, err
	}
	return change, nil
}
