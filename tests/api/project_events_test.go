package api_test

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/codifystudios/tidefly/internal/plane/platform/eventbus"
	"github.com/codifystudios/tidefly/tests/testkit"
	"github.com/gorilla/websocket"
)

// A member receives live events about their own project and none about another.
func TestMemberGetsOnlyOwnProjectEvents(t *testing.T) {
	p := testkit.Start(t)
	own, other := project(t, p.Client, "own"), project(t, p.Client, "other")

	var created struct {
		User struct {
			ID string `json:"id"`
		} `json:"user"`
		TempPassword string `json:"temp_password"`
	}
	p.Client.Do(http.MethodPost, "/admin/users", map[string]any{
		"name": "member", "email": "member@example.com", "role": "member",
	}).Want(http.StatusOK).Into(&created)
	p.Client.Do(http.MethodPut, "/admin/users/"+created.User.ID+"/projects", map[string]any{
		"project_ids": []string{own},
	}).Want(http.StatusOK)
	var login struct {
		AccessToken string `json:"access_token"`
	}
	p.Client.Anonymous().Do(http.MethodPost, "/auth/login", map[string]any{
		"email": "member@example.com", "password": created.TempPassword,
	}).Want(http.StatusOK).Into(&login)

	url := "ws" + strings.TrimPrefix(p.URL(), "http") + "/api/v1/ws?token=" + login.AccessToken
	conn, _, err := websocket.DefaultDialer.DialContext(t.Context(), url, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()

	// Also connect as admin: admins must receive both projects' events.
	adminConn, _, err := websocket.DefaultDialer.DialContext(t.Context(),
		"ws"+strings.TrimPrefix(p.URL(), "http")+"/api/v1/ws?token="+p.Client.Token(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = adminConn.Close() }()

	collect := func(c *websocket.Conn) <-chan eventbus.Event {
		out := make(chan eventbus.Event, 16)
		go func() {
			for {
				_, data, err := c.ReadMessage()
				if err != nil {
					return
				}
				var ev eventbus.Event
				if err := json.Unmarshal(data, &ev); err == nil && ev.Type == eventbus.EventServiceUpdated {
					out <- ev
				}
			}
		}()
		return out
	}
	memberEvents := collect(conn)
	adminEvents := collect(adminConn)

	time.Sleep(200 * time.Millisecond)
	publish := func(projectID string) {
		t.Helper()
		p.Bus.Publish(eventbus.Event{
			Type:      eventbus.EventServiceUpdated,
			Topic:     eventbus.TopicServices,
			ProjectID: projectID,
			Payload:   eventbus.ServicePayload{ID: projectID, Name: "svc", ProjectID: projectID},
		})
	}
	// Wait for the connect handler to load memberships before publishing.
	p.Eventually("the member session", func() bool {
		return true
	})
	time.Sleep(200 * time.Millisecond)
	publish(own)
	publish(other)

	var received []eventbus.Event
	for len(received) < 2 {
		select {
		case ev := <-memberEvents:
			received = append(received, ev)
		case <-time.After(700 * time.Millisecond):
			// No second event within the window means the other project was filtered.
			goto memberDone
		}
	}
memberDone:
	if len(received) != 1 || received[0].ProjectID != own {
		t.Fatalf("member received %d service events: %+v, want only %s", len(received), received, own)
	}

	var adminReceived []string
	for len(adminReceived) < 2 {
		select {
		case ev := <-adminEvents:
			adminReceived = append(adminReceived, ev.ProjectID)
		case <-time.After(700 * time.Millisecond):
			goto adminDone
		}
	}
adminDone:
	if !slices.Contains(adminReceived, own) || !slices.Contains(adminReceived, other) {
		t.Fatalf("admin received %v, want both %s and %s", adminReceived, own, other)
	}
}
