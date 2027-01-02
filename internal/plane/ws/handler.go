package ws

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/codifystudios/tidefly/internal/plane/auth"
	"github.com/codifystudios/tidefly/internal/plane/models"
	"github.com/codifystudios/tidefly/internal/plane/platform/eventbus"
	"github.com/codifystudios/tidefly/internal/plane/platform/logger"
	"github.com/codifystudios/tidefly/internal/plane/platform/metrics"
	"github.com/olahol/melody"
	"gorm.io/gorm"
)

type Handler struct {
	db      *gorm.DB
	bus     *eventbus.Bus
	jwtSvc  *auth.JWTService
	log     *logger.Logger
	metrics *metrics.Registry
}

func NewHandler(db *gorm.DB, bus *eventbus.Bus, jwtSvc *auth.JWTService, log *logger.Logger, reg *metrics.Registry) *Handler {
	h := &Handler{db: db, bus: bus, jwtSvc: jwtSvc, log: log, metrics: reg}
	h.setupHandlers()
	return h
}

type clientMsg struct {
	Type   string   `json:"type"`
	Topics []string `json:"topics,omitempty"`
}

const adminKey = "admin"

func isAdmin(s *melody.Session) bool {
	admin, _ := s.Get(adminKey)
	return admin == true
}

// initialTopics keeps events about other projects away from members.
func initialTopics(s *melody.Session) []string {
	if isAdmin(s) {
		return []string{"*"}
	}
	return []string{eventbus.TopicMetrics, eventbus.TopicServices, eventbus.TopicDeploy}
}

func (h *Handler) setupHandlers() {
	m := h.bus.Melody()
	m.HandleConnect(func(s *melody.Session) {
		userID, _ := s.Get("user_id")
		var projects []string
		if id, ok := userID.(string); ok && id != "" && !isAdmin(s) {
			if err := h.db.Model(&models.ProjectMember{}).
				Where("user_id = ?", id).Pluck("project_id", &projects).Error; err != nil {
				h.log.Errorw("ws", "load memberships", "error", err)
			}
		}
		h.bus.SetProjects(s, projects)
		h.bus.SetTopics(s, initialTopics(s))
		go func() {
			time.Sleep(100 * time.Millisecond)
			// The charts start with what was measured before.
			for _, sample := range h.metrics.History() {
				if data, err := json.Marshal(eventbus.MetricsEvent(sample)); err == nil {
					_ = s.Write(data)
				}
			}
		}()
	})
	m.HandleMessage(func(s *melody.Session, msg []byte) {
		var cm clientMsg
		if err := json.Unmarshal(msg, &cm); err != nil {
			return
		}
		switch cm.Type {
		case "subscribe":
			if len(cm.Topics) > 0 && isAdmin(s) {
				h.bus.SetTopics(s, cm.Topics)
			}
		case "ping":
			pong, _ := json.Marshal(map[string]string{"type": "pong"})
			_ = s.Write(pong)
		}
	})
	m.HandleError(func(s *melody.Session, err error) {
		h.log.Info("ws", "client disconnected: "+err.Error())
	})
}

func (h *Handler) ServeWS(w http.ResponseWriter, r *http.Request) {
	token := r.URL.Query().Get("token")
	if token == "" {
		http.Error(w, `{"message":"missing token"}`, http.StatusUnauthorized)
		return
	}
	claims, err := h.jwtSvc.ValidateAccessToken(token)
	if err != nil {
		http.Error(w, `{"message":"invalid token"}`, http.StatusUnauthorized)
		return
	}
	keys := map[string]any{adminKey: claims.Role == string(models.RoleAdmin), "user_id": claims.UserID}
	if err := h.bus.Melody().HandleRequestWithKeys(w, r, keys); err != nil {
		h.log.Errorw("ws", "websocket upgrade failed", "error", err)
	}
}
