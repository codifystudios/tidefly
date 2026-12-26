package template

import (
	"github.com/codifystudios/tidefly/internal/plane/httpx"
	"github.com/danielgtaylor/huma/v2"
)

func (h *Handler) RegisterRoutes(api huma.API, mw huma.Middlewares) {
	huma.Register(api, httpx.Op("templates-list", "GET", httpx.V1+"/templates", "List templates", "Templates", mw...), h.listTemplates)
	huma.Register(api, httpx.Op("templates-get", "GET", httpx.V1+"/templates/{slug}", "Get template", "Templates", mw...), h.getTemplate)
}
