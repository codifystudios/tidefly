package events

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/codifystudios/tidefly/internal/plane/access"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/middleware"
	"gorm.io/gorm"
)

type Handler struct {
	rt     runtime.Runtime
	access *access.Store
}

func NewHandler(rt runtime.Runtime, db *gorm.DB) *Handler {
	return &Handler{rt: rt, access: access.NewStore(db)}
}

// Stream forwards container events to the signed-in user's current scope.
// Admins see every owned container; members only see containers of their
// projects. The scope is checked on every event, so removal takes effect on an
// open stream without reconnecting.
func (h *Handler) Stream(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)

	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming not supported", http.StatusInternalServerError)
		return
	}

	sendEvent := func(event, data string) {
		_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, data)
		flusher.Flush()
	}

	// Fail closed: without a signed-in user, no stream is allowed.
	user := middleware.UserFromHumaCtx(r.Context())
	if user == nil {
		sendEvent("error", `{"message":"unauthorized"}`)
		return
	}

	allowed := func(evt runtime.ContainerEvent) bool {
		scopeCtx, scopeCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer scopeCancel()
		scopeCtx = context.WithValue(scopeCtx, middleware.UserKey, user)
		scope, err := h.access.Scope(scopeCtx)
		if err != nil {
			// Drop the event rather than leak to a stale scope.
			return false
		}
		return scope.Container(evt.Labels, nil)
	}

	eventCh, errCh := h.rt.EventStream(ctx)
	sendEvent("ping", "connected")

	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case err := <-errCh:
			if err != nil {
				sendEvent("error", `{"message":"runtime event stream disconnected"}`)
			}
			return
		case evt, ok := <-eventCh:
			if !ok {
				return
			}
			if !allowed(evt) {
				continue
			}
			data, _ := json.Marshal(evt)
			sendEvent("container", string(data))
		case <-ticker.C:
			sendEvent("ping", "keepalive")
		}
	}
}
