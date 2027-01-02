package eventbus

import (
	"encoding/json"
	"sync"

	"github.com/olahol/melody"
)

// Bus is the central WebSocket event broadcaster.
type Bus struct {
	m  *melody.Melody
	mu sync.RWMutex
}

func New() *Bus {
	m := melody.New()
	m.Config.MaxMessageSize = 4096
	return &Bus{m: m}
}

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
		// Events without a project (metrics, worker status) are visible to
		// every signed-in session. Project events reach only members of that
		// project, unless they explicitly subscribe to a wider topic set.
		if event.ProjectID == "" {
			return true
		}
		projects, _ := s.Get("projects")
		allowed, _ := projects.(map[string]bool)
		return allowed[event.ProjectID]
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
