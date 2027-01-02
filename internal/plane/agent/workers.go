package agent

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"gorm.io/gorm"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime/remote"
	"github.com/codifystudios/tidefly/internal/plane/middleware"
	"github.com/codifystudios/tidefly/internal/plane/models"
	"github.com/codifystudios/tidefly/internal/plane/platform/ca"
	"github.com/codifystudios/tidefly/internal/plane/platform/eventbus"
	"github.com/codifystudios/tidefly/internal/plane/platform/logger"
	"github.com/codifystudios/tidefly/internal/plane/platform/version"
)

// ── Register ──────────────────────────────────────────────────────────────────

type workerRegisterInput struct {
	Body struct {
		Token        string `json:"token"                   required:"true"`
		WorkerID     string `json:"worker_id"               required:"true"`
		Name         string `json:"name"                    required:"true"`
		Description  string `json:"description,omitempty"`
		AgentVersion string `json:"agent_version,omitempty"`
		OS           string `json:"os,omitempty"`
		Arch         string `json:"arch,omitempty"`
		RuntimeType  string `json:"runtime_type,omitempty"`
	}
}

type registerOutput struct {
	Body struct {
		WorkerID  string `json:"worker_id"`
		CertPEM   string `json:"cert_pem"`
		KeyPEM    string `json:"key_pem"`
		CACertPEM string `json:"ca_cert_pem"`
		ExpiresAt string `json:"expires_at"`
	}
}

func (h *Handler) register(_ context.Context, input *workerRegisterInput) (*registerOutput, error) {
	worker, bundle, err := h.svc.Register(WorkerRegisterInput{
		Token:        input.Body.Token,
		WorkerID:     input.Body.WorkerID,
		Name:         input.Body.Name,
		Description:  input.Body.Description,
		AgentVersion: input.Body.AgentVersion,
		OS:           input.Body.OS,
		Arch:         input.Body.Arch,
		RuntimeType:  input.Body.RuntimeType,
	})
	if err != nil {
		switch {
		case errors.Is(err, ErrWorkerExists):
			return nil, huma.Error409Conflict("worker already registered")
		case errors.Is(err, ErrInvalidToken):
			return nil, huma.Error401Unauthorized(err.Error())
		default:
			h.log.Error("agent", "register failed", err)
			return nil, huma.Error500InternalServerError("registration failed")
		}
	}

	out := &registerOutput{}
	// A server removed before gets another ID than the one it asked with.
	out.Body.WorkerID = worker.ID
	out.Body.CertPEM = bundle.CertPEM
	out.Body.KeyPEM = bundle.KeyPEM
	out.Body.CACertPEM = bundle.CACertPEM
	out.Body.ExpiresAt = bundle.ExpiresAt.Format(time.RFC3339)
	return out, nil
}

// ── RenewCert ─────────────────────────────────────────────────────────────────

type renewCertInput struct {
	Body struct {
		WorkerID  string `json:"worker_id"  required:"true"`
		Time      int64  `json:"time"       required:"true" doc:"Unix time of the signature"`
		Signature []byte `json:"signature"  required:"true" doc:"ML-DSA signature with the current key"`
	}
}

type renewCertOutput struct {
	Body struct {
		CertPEM   string `json:"cert_pem"`
		KeyPEM    string `json:"key_pem"`
		CACertPEM string `json:"ca_cert_pem"`
		ExpiresAt string `json:"expires_at"`
	}
}

func (h *Handler) renewCert(_ context.Context, input *renewCertInput) (*renewCertOutput, error) {
	bundle, err := h.svc.RenewCert(input.Body.WorkerID, input.Body.Time, input.Body.Signature)
	if err != nil {
		if errors.Is(err, ca.ErrBadProof) {
			return nil, huma.Error401Unauthorized("invalid signature")
		}
		if errors.Is(err, ErrWorkerNotFound) {
			return nil, huma.Error404NotFound("worker not found")
		}
		h.log.Error("agent", "renew cert failed", err)
		return nil, huma.Error500InternalServerError("failed to renew certificate")
	}

	out := &renewCertOutput{}
	out.Body.CertPEM = bundle.CertPEM
	out.Body.KeyPEM = bundle.KeyPEM
	out.Body.CACertPEM = bundle.CACertPEM
	out.Body.ExpiresAt = bundle.ExpiresAt.Format(time.RFC3339)
	return out, nil
}

// ── CreateToken ───────────────────────────────────────────────────────────────

type createTokenInput struct {
	Body struct {
		Label string `json:"label,omitempty"`
	}
}

type createTokenOutput struct {
	Body struct {
		Token     string `json:"token"`
		ExpiresAt string `json:"expires_at"`
		Label     string `json:"label"`
	}
}

func (h *Handler) createToken(ctx context.Context, input *createTokenInput) (*createTokenOutput, error) {
	claims := middleware.UserFromHumaCtx(ctx)
	if claims == nil {
		return nil, huma.Error401Unauthorized("unauthorized")
	}
	token, err := h.svc.CreateToken(claims.UserID, input.Body.Label)
	if err != nil {
		h.log.Error("agent", "create token failed", err)
		return nil, huma.Error500InternalServerError("failed to create token")
	}

	out := &createTokenOutput{}
	out.Body.Token = token.Token
	out.Body.ExpiresAt = token.ExpiresAt.Format(time.RFC3339)
	out.Body.Label = token.Label
	return out, nil
}

// ── ListTokens ────────────────────────────────────────────────────────────────

type listTokensOutput struct {
	Body []models.WorkerRegistrationToken
}

func (h *Handler) listTokens(ctx context.Context, _ *struct{}) (*listTokensOutput, error) {
	claims := middleware.UserFromHumaCtx(ctx)
	if claims == nil {
		return nil, huma.Error401Unauthorized("unauthorized")
	}
	tokens, err := h.svc.ListTokens(claims.UserID)
	if err != nil {
		return nil, huma.Error500InternalServerError("failed to list tokens")
	}
	return &listTokensOutput{Body: tokens}, nil
}

// ── ListWorkers ───────────────────────────────────────────────────────────────

type listWorkersOutput struct {
	Body []models.WorkerNode
}

func (h *Handler) listWorkers(ctx context.Context, _ *struct{}) (*listWorkersOutput, error) {
	workers, err := h.svc.List()
	if err != nil {
		return nil, huma.Error500InternalServerError("failed to list workers")
	}
	h.agentClient.addMissingLimits(ctx, workers)
	for i := range workers {
		w := &workers[i]
		w.Updating = updating(w)
		w.UpdateAvailable = w.Status == models.WorkerStatusConnected && outdated(w.AgentVersion)
	}
	// Members choose a server by name; where it is and who added it is not theirs.
	if u := middleware.UserFromHumaCtx(ctx); u == nil || u.Role != string(models.RoleAdmin) {
		for i := range workers {
			workers[i].LastSeenIP, workers[i].RegisteredByUserID, workers[i].UpdateError = "", "", ""
		}
	}
	return &listWorkersOutput{Body: workers}, nil
}

// ── RevokeWorker ──────────────────────────────────────────────────────────────

type revokeWorkerInput struct {
	ID string `path:"id"`
}

func (h *Handler) revokeWorker(ctx context.Context, input *revokeWorkerInput) (*struct{}, error) {
	claims := middleware.UserFromHumaCtx(ctx)
	if claims == nil {
		return nil, huma.Error401Unauthorized("unauthorized")
	}
	if err := h.svc.Revoke(input.ID, claims.UserID); err != nil {
		h.log.Error("agent", "revoke worker failed", err)
		return nil, huma.Error500InternalServerError("failed to revoke worker")
	}
	h.agentClient.Disconnect(input.ID)
	h.bus.Publish(eventbus.Event{
		Type:    eventbus.EventWorkerUpdated,
		Topic:   eventbus.TopicWorkers,
		Payload: eventbus.WorkerUpdatedPayload{ID: input.ID, Status: "revoked"},
	})
	return &struct{}{}, nil
}

// ── DeleteWorker ──────────────────────────────────────────────────────────────

type deleteWorkerInput struct {
	ID string `path:"id"`
}

func (h *Handler) deleteWorker(ctx context.Context, input *deleteWorkerInput) (*struct{}, error) {
	claims := middleware.UserFromHumaCtx(ctx)
	if claims == nil {
		return nil, huma.Error401Unauthorized("unauthorized")
	}
	worker, err := h.svc.Delete(input.ID)
	if err != nil {
		if errors.Is(err, ErrWorkerNotRevoked) {
			return nil, huma.Error404NotFound("worker not found or not revoked")
		}
		h.log.Error("agent", "delete worker failed", err)
		return nil, huma.Error500InternalServerError("failed to delete worker")
	}
	h.bus.Publish(eventbus.Event{
		Type:    eventbus.EventWorkerUpdated,
		Topic:   eventbus.TopicWorkers,
		Payload: eventbus.WorkerUpdatedPayload{ID: worker.ID, Status: "deleted"},
	})
	return &struct{}{}, nil
}

const (
	// updateWait is how long an update counts as running. A plane that restarts
	// in between forgets to ask for its end.
	updateWait = 15 * time.Minute

	colUpdateTarget = "update_target"
	colUpdateError  = "update_error"
)

// outdated reports whether an agent can be brought to the version of the plane.
// A plane that is no release has none to offer.
func outdated(agent string) bool {
	plane := strings.TrimPrefix(version.Version, "v")
	return strings.Contains(plane, ".") && version.Greater(plane, strings.TrimPrefix(agent, "v"))
}

func updating(w *models.WorkerNode) bool {
	return w.UpdateTarget != "" && w.UpdateStartedAt != nil && time.Since(*w.UpdateStartedAt) < updateWait
}

// judgeUpdate settles an update once the agent says which version it is.
func judgeUpdate(w *models.WorkerNode) {
	have := strings.TrimPrefix(w.AgentVersion, "v")
	switch {
	case w.UpdateTarget == "":
		if have == strings.TrimPrefix(version.Version, "v") {
			w.UpdateError = ""
		}
		return
	case have == w.UpdateTarget:
		w.UpdateError = ""
	default:
		w.UpdateError = "The update failed and the old agent runs again. " +
			"The log of the container tidefly-agent_updater on this server says why."
	}
	w.UpdateTarget, w.UpdateStartedAt = "", nil
}

type updateWorkerInput struct {
	ID string `path:"id"`
}

func (h *Handler) updateWorker(ctx context.Context, input *updateWorkerInput) (*struct{}, error) {
	w, err := h.svc.Worker(input.ID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, huma.Error404NotFound("worker not found")
	}
	if err != nil {
		return nil, fmt.Errorf("load worker: %w", err)
	}
	switch {
	case !h.agentClient.IsConnected(w.ID):
		return nil, huma.Error409Conflict("the server is offline")
	case !outdated(w.AgentVersion):
		return nil, huma.Error409Conflict("the agent is as new as the plane")
	case updating(w):
		return nil, huma.Error409Conflict("an update is running")
	}
	target := strings.TrimPrefix(version.Version, "v")
	if err := h.svc.NoteUpdate(w.ID, map[string]any{
		colUpdateTarget: target, "update_started_at": time.Now(), colUpdateError: "",
	}); err != nil {
		return nil, err
	}
	h.log.Audit(ctx, logger.AuditEntry{Action: logger.AuditWorkerUpdate, ResourceID: w.ID, Success: true})
	h.changed(w)
	// The pull takes longer than a request should.
	go h.runUpdate(context.WithoutCancel(ctx), w, target)
	return nil, nil
}

func (h *Handler) runUpdate(ctx context.Context, w *models.WorkerNode, target string) {
	ctx, cancel := context.WithTimeout(ctx, updateWait)
	defer cancel()
	rt, ok := h.agentClient.Runtime(w.ID, "").(*remote.Runtime)
	if !ok {
		return
	}
	err := rt.UpdateAgent(ctx, target)
	if err == nil {
		// The new agent settles it when it says hello.
		return
	}
	message := "The update failed: " + err.Error()
	if errors.Is(err, remote.ErrUnsupported) {
		message = "This agent cannot update itself yet. Run the install script on the server once more."
	}
	if err := h.svc.FailUpdate(w.ID, target, message); err != nil {
		h.log.Error("agent", "note the failed update", err)
	}
	h.changed(w)
}

// changed has the dashboard load the servers anew.
func (h *Handler) changed(w *models.WorkerNode) {
	status := models.WorkerStatusDisconnected
	if h.agentClient.IsConnected(w.ID) {
		status = models.WorkerStatusConnected
	}
	h.bus.Publish(eventbus.Event{
		Type:    eventbus.EventWorkerUpdated,
		Topic:   eventbus.TopicWorkers,
		Payload: eventbus.WorkerUpdatedPayload{ID: w.ID, Name: w.Name, Status: string(status), Refresh: true},
	})
}
