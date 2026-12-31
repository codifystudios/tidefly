package project

import (
	"github.com/codifystudios/tidefly/internal/plane/httpx"
	"github.com/danielgtaylor/huma/v2"
)

func (h *Handler) RegisterRoutes(api huma.API, mw, adminMw huma.Middlewares) {
	huma.Register(api, httpx.Op("projects-list", "GET", httpx.V1+"/projects", "List projects", "Projects", mw...), h.list)
	huma.Register(api, httpx.Op("projects-create", "POST", httpx.V1+"/projects", "Create project", "Projects", adminMw...), h.create)
	huma.Register(api, httpx.Op("projects-get", "GET", httpx.V1+"/projects/{id}", "Get project", "Projects", mw...), h.get)
	huma.Register(api, httpx.Op("projects-update", "PUT", httpx.V1+"/projects/{id}", "Update project", "Projects", adminMw...), h.update)
	huma.Register(api, httpx.Op("projects-delete", "DELETE", httpx.V1+"/projects/{id}", "Delete project", "Projects", adminMw...), h.delete)
	huma.Register(api, httpx.Op("projects-containers", "GET", httpx.V1+"/projects/{id}/containers", "Project containers", "Projects", mw...), h.listContainers)
	huma.Register(api, httpx.Op("projects-secrets-list", "GET", httpx.V1+"/projects/{id}/secrets", "List secrets", "Projects", mw...), h.listSecrets)
	huma.Register(api, httpx.Op("projects-secrets-set", "PUT", httpx.V1+"/projects/{id}/secrets/{name}", "Set a secret", "Projects", adminMw...), h.setSecret)
	huma.Register(api, httpx.Op("projects-secrets-delete", "DELETE", httpx.V1+"/projects/{id}/secrets/{name}", "Delete a secret", "Projects", adminMw...), h.deleteSecret)
}
