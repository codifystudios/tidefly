package setup

import (
	"github.com/codifystudios/tidefly/internal/plane/httpx"
	"github.com/danielgtaylor/huma/v2"
)

func (h *Handler) RegisterRoutes(api huma.API) {
	huma.Register(api, httpx.Op(
		"setup-admin", "POST", httpx.V1+"/setup/admin",
		"Create initial admin user (only works if no users exist)", "Setup",
	), h.setupAdmin)
}
