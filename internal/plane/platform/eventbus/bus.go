package eventbus

import (
	"encoding/json"
	"sync"

	"github.com/codifystudios/tidefly/internal/plane/models"
	"github.com/olahol/melody"
	"gorm.io/gorm"
)

// Bus is the central WebSocket event broadcaster.
type Bus struct {
	m  *melody.Melody
	mu sync.RWMutex
	db *gorm.DB
}

func New() *Bus {
	m := melody.New()
	m.Config.MaxMessageSize = 4096
	return &Bus{m: m}
}

// SetMembershipStore installs the database used to check current project
// memberships when publishing, so removal takes effect without reconnecting.
func (b *Bus) SetMembershipStore(db *gorm.DB) { b.db = db }

// Melody exposes the underlying melody instance for route registration.
func (b *Bus) Melody() *melody.Melody {
	return b.m
}

// Publish broadcasts an event to all sessions subscribed to the event's topic.
func (b *Bus) Publish(event Event) {
	data, err := json.Marshal(event)
	if err != nil {
		return
	}
	_ = b.m.BroadcastFilter(data, func(s *melody.Session) bool {
		b.mu.RLock()
		defer b.mu.RUnlock()
		if admin, _ := s.Get("admin"); admin == true {
			return true
		}
		raw, exists := s.Get("topics")
		if !exists {
			return false
		}
		topics, ok := raw.(map[string]bool)
		if !ok {
			return false
		}
		if !topics[event.Topic] && !topics["*"] {
			return false
		}
		// Fail closed: for a member, only metrics and events explicitly tagged
		// with one of their projects pass.
		if event.ProjectID == "" {
			return event.Topic == TopicMetrics
		}
		// Memberships may have changed since connect; check the database on
		// every project event so removal takes effect without a reconnect.
		if b.db == nil {
			return false
		}
		userID, _ := s.Get("user_id")
		id, ok := userID.(string)
		if !ok || id == "" {
			return false
		}
		var count int64
		if err := b.db.Model(&models.ProjectMember{}).
			Where("user_id = ? AND project_id = ?", id, event.ProjectID).
			Count(&count).Error; err != nil {
			return false
		}
		if count > 0 {
			return true
		}
		projects, _ := s.Get("projects")
		if allowed, ok := projects.(map[string]bool); ok {
			allowed[event.ProjectID] = false
		}
		return false
	})
}

// SetProjects stores the project IDs a session may see.
func (b *Bus) SetProjects(s *melody.Session, ids []string) {
	m := make(map[string]bool, len(ids))
	for _, id := range ids {
		m[id] = true
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	s.Set("projects", m)
}

// SetTopics stores the subscribed topics on a session.
func (b *Bus) SetTopics(s *melody.Session, topics []string) {
	m := make(map[string]bool, len(topics))
	for _, t := range topics {
		m[t] = true
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	s.Set("topics", m)
}
