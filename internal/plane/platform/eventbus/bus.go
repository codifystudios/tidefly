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

// membersOfProject loads the current members of a project once per publish.
func (b *Bus) membersOfProject(projectID string) map[string]bool {
	members := map[string]bool{}
	if b.db == nil || projectID == "" {
		return members
	}
	var ids []string
	if err := b.db.Model(&models.ProjectMember{}).
		Where("project_id = ?", projectID).Pluck("user_id", &ids).Error; err != nil {
		return members
	}
	for _, id := range ids {
		members[id] = true
	}
	return members
}

// Publish broadcasts an event to all sessions subscribed to the event's topic.
func (b *Bus) Publish(event Event) {
	data, err := json.Marshal(event)
	if err != nil {
		return
	}
	// Fail closed: for a member, an event without a project passes only on
	// metrics; a project event passes only for current members of that project.
	members := b.membersOfProject(event.ProjectID)
	_ = b.m.BroadcastFilter(data, func(s *melody.Session) bool {
		b.mu.RLock()
		defer b.mu.RUnlock()
		raw, exists := s.Get("topics")
		if !exists {
			return false
		}
		topics, ok := raw.(map[string]bool)
		if !ok || (!topics[event.Topic] && !topics["*"]) {
			return false
		}
		if admin, _ := s.Get("admin"); admin == true {
			return true
		}
		if event.ProjectID == "" {
			return event.Topic == TopicMetrics
		}
		userID, _ := s.Get("user_id")
		id, ok := userID.(string)
		return ok && members[id]
	})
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
