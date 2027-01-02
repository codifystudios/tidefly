package events

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/middleware"
	"github.com/codifystudios/tidefly/internal/plane/models"
	"gorm.io/gorm"
)

type Handler struct {
	rt runtime.Runtime
	db *gorm.DB
}

func NewHandler(rt runtime.Runtime, db *gorm.DB) *Handler {
	return &Handler{rt: rt, db: db}
}

// Stream forwards container events to the signed-in user. Admins see every
// owned container; members only see containers of the projects they belong to.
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

	user := middleware.UserFromHumaCtx(r.Context())
	admin := user != nil && user.Role == string(models.RoleAdmin)
	var projects, services map[string]bool
	if !admin && user != nil {
		// Fail closed if memberships cannot be loaded.
		var ids []string
		if err := h.db.WithContext(ctx).Model(&models.ProjectMember{}).
			Where("user_id = ?", user.UserID).Pluck("project_id", &ids).Error; err != nil {
			sendEvent("error", `{"message":"could not load project memberships"}`)
			return
		}
		projects = make(map[string]bool, len(ids))
		for _, id := range ids {
			projects[id] = true
		}
		if len(ids) > 0 {
			var svcs []models.Service
			if err := h.db.WithContext(ctx).Select("id", "project_id").
				Where("project_id IN ?", ids).Find(&svcs).Error; err != nil {
				sendEvent("error", `{"message":"could not load project memberships"}`)
				return
			}
			services = make(map[string]bool, len(svcs))
			for _, svc := range svcs {
				services[svc.ID.String()] = true
			}
		}
	}

	// A member only sees a live event if it belongs to one of their projects.
	// Project IDs come from the container labels Tidefly sets on deploy.
	allowed := func(evt runtime.ContainerEvent) bool {
		if admin {
			return true
		}
		if user == nil {
			return false
		}
		// Only what Tidefly deployed is in a member's reach.
		if !runtime.Owned(evt.Labels) {
			return false
		}
		for _, key := range []string{"tidefly.project", "tidefly-plane.project_id", "tidefly.project_id"} {
			if id := evt.Labels[key]; id != "" {
				return projects[id]
			}
		}
		if id := evt.Labels["tidefly.service-id"]; id != "" {
			return services[id]
		}
		return false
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
