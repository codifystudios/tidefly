package agent

import (
	"net/http"

	"github.com/codifystudios/tidefly/internal/plane/httpx"
	"github.com/codifystudios/tidefly/internal/plane/middleware"
	"github.com/danielgtaylor/huma/v2"
	"github.com/go-chi/chi/v5"
)

func (h *Handler) RegisterRoutes(
	api huma.API,
	r chi.Router,
	mw huma.Middlewares,
	adminMw huma.Middlewares,
	sseAuth func(http.Handler) http.Handler,
) {
	// ── Public ────────────────────────────────────────────────────────────────
	huma.Register(api, httpx.Op("agent-register", http.MethodPost, httpx.V1+"/agent/register", "Register a worker agent", "Agent"), h.register)

	// Authenticated by a signature of the worker's current key.
	huma.Register(api, httpx.Op("agent-renew-cert", http.MethodPost, httpx.V1+"/agent/renew", "Renew worker mTLS certificate", "Agent"), h.renewCert)

	// ── Admin only ────────────────────────────────────────────────────────────
	huma.Register(api, httpx.Op("agent-create-token", http.MethodPost, httpx.V1+"/agent/tokens", "Create a worker registration token", "Agent", adminMw...), h.createToken)
	huma.Register(api, httpx.Op("agent-list-tokens", http.MethodGet, httpx.V1+"/agent/tokens", "List registration tokens", "Agent", adminMw...), h.listTokens)
	huma.Register(api, httpx.Op("agent-list-workers", http.MethodGet, httpx.V1+"/agent/workers", "List registered worker nodes", "Agent", mw...), h.listWorkers)
	huma.Register(api, httpx.Op("agent-revoke-worker", http.MethodDelete, httpx.V1+"/agent/workers/{id}", "Revoke a worker node", "Agent", adminMw...), h.revokeWorker)
	huma.Register(api, httpx.Op("agent-delete-worker", http.MethodDelete, httpx.V1+"/agent/workers/{id}/permanent", "Permanently delete a revoked worker node", "Agent", adminMw...), h.deleteWorker)

	huma.Register(api, httpx.Op("agent-update-worker", http.MethodPost, httpx.V1+"/agent/workers/{id}/update", "Update the agent of a worker to the version of the plane", "Agent", adminMw...), h.updateWorker)

	// ── Worker containers ─────────────────────────────────────────────────────
	huma.Register(api, httpx.Op("agent-list-worker-containers", http.MethodGet, httpx.V1+"/agent/workers/{id}/containers", "List containers on a worker node", "Agent", adminMw...), h.listWorkerContainers)

	// ── SSE — Worker container logs via gRPC tunnel ───────────────────────────
	r.With(sseAuth, middleware.RequireAdminHTTP).Get(httpx.V1+"/agent/workers/{id}/containers/{containerID}/logs", h.WorkerContainerLogs)
}
