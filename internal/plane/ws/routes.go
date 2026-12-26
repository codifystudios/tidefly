package ws

import (
	"github.com/codifystudios/tidefly/internal/plane/httpx"
	"github.com/go-chi/chi/v5"
)

func (h *Handler) RegisterRoutes(r chi.Router) {
	r.Get(httpx.V1+"/ws", h.ServeWS)
}
