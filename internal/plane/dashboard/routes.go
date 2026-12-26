package dashboard

import (
	"github.com/codifystudios/tidefly/internal/plane/httpx"
	"github.com/danielgtaylor/huma/v2"
)

func (h *Handler) RegisterRoutes(api huma.API, mw huma.Middlewares) {
	huma.Register(
		api,
		httpx.Op("dashboard-overview", "GET", httpx.V1+"/dashboard/overview", "Dashboard overview", "Dashboard", mw...),
		h.overview,
	)
}
