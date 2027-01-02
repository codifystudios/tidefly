package api_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/codifystudios/tidefly/internal/plane/models"
	"github.com/codifystudios/tidefly/internal/plane/platform/eventbus"
	"github.com/codifystudios/tidefly/tests/testkit"
	"github.com/gorilla/websocket"
)

// expectNoForeignEvents fails if a member sees an event of another project or
// an untagged event other than metrics.
func expectNoForeignEvents(t *testing.T, ev eventbus.Event, own string) {
	t.Helper()
	if ev.ProjectID != "" && ev.ProjectID != own {
		t.Fatalf("member received event of another project: %+v", ev)
	}
	if ev.Topic != eventbus.TopicMetrics && ev.ProjectID == "" {
		t.Fatalf("member received an untagged %s event: %+v", ev.Topic, ev)
	}
}

// waitForOwnService waits until the member sees its own service.created event.
func waitForOwnService(t *testing.T, events <-chan eventbus.Event, own string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case ev := <-events:
			expectNoForeignEvents(t, ev, own)
			if ev.Type == eventbus.EventServiceCreated && ev.ProjectID == own {
				if payload, ok := ev.Payload.(map[string]any); ok && payload["name"] == "ownsvc" {
					return
				}
			}
		case <-time.After(100 * time.Millisecond):
		}
	}
	t.Fatal("member did not receive its own service.created event")
}

// waitForAdminNames waits until the admin sees all three service.created events.
func waitForAdminNames(t *testing.T, events <-chan eventbus.Event) {
	t.Helper()
	names := map[string]bool{}
	deadline := time.Now().Add(10 * time.Second)
	for len(names) < 3 && time.Now().Before(deadline) {
		select {
		case ev := <-events:
			if ev.Type == eventbus.EventServiceCreated {
				if payload, ok := ev.Payload.(map[string]any); ok {
					names[payload["name"].(string)] = true
				}
			}
		case <-time.After(500 * time.Millisecond):
		}
	}
	for _, name := range []string{"ownsvc", "othersvc", "globalsvc"} {
		if !names[name] {
			t.Errorf("admin did not receive %s", name)
		}
	}
}

// A member receives no live events about services of other projects or without
// a project, while an admin receives all of them.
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

	connect := func(token string) *websocket.Conn {
		t.Helper()
		url := "ws" + strings.TrimPrefix(p.URL(), "http") + "/api/v1/ws?token=" + token
		conn, _, err := websocket.DefaultDialer.DialContext(t.Context(), url, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = conn.Close() })
		return conn
	}
	memberConn := connect(login.AccessToken)
	adminConn := connect(p.Client.Token())

	collect := func(c *websocket.Conn) <-chan eventbus.Event {
		out := make(chan eventbus.Event, 64)
		go func() {
			for {
				_, data, err := c.ReadMessage()
				if err != nil {
					return
				}
				var ev eventbus.Event
				if err := json.Unmarshal(data, &ev); err == nil {
					out <- ev
				}
			}
		}()
		return out
	}
	memberEvents := collect(memberConn)
	adminEvents := collect(adminConn)

	// Real actions: one service in the member's project, one in the other
	// project, and one without a project. The admin sees all three; the member
	// sees none of these topics from the foreign/unassigned services.
	ownSvc := apply(t, p, own, `apiVersion: tidefly/v1
kind: service
metadata: {name: ownsvc}
spec:
  container: {image: "nginx:1.29"}
`)
	otherSvc := apply(t, p, other, `apiVersion: tidefly/v1
kind: service
metadata: {name: othersvc}
spec:
  container: {image: "nginx:1.29"}
`)
	globalSvc := apply(t, p, "", `apiVersion: tidefly/v1
kind: service
metadata: {name: globalsvc}
spec:
  container: {image: "nginx:1.29"}
`)

	// Delete the foreign and unassigned services so service.deleted events
	// are published too.
	p.Client.Do(http.MethodDelete, "/manifest/"+otherSvc.ID, nil).Want(http.StatusNoContent)
	p.Client.Do(http.MethodDelete, "/manifest/"+globalSvc.ID, nil).Want(http.StatusNoContent)
	p.Eventually("the foreign services to be gone", func() bool {
		return p.Client.Do(http.MethodGet, "/manifest/"+otherSvc.ID, nil).Status == http.StatusNotFound &&
			p.Client.Do(http.MethodGet, "/manifest/"+globalSvc.ID, nil).Status == http.StatusNotFound
	})

	waitForAdminNames(t, adminEvents)

	waitForOwnService(t, memberEvents, own)

	// Remove the member while the connection stays open, then publish a
	// marker event on the same project. The admin sees it; the member must not.
	p.Client.Do(http.MethodPut, "/admin/users/"+created.User.ID+"/projects", map[string]any{
		"project_ids": []string{},
	}).Want(http.StatusOK)
	p.Eventually("the membership to be removed", func() bool {
		var count int64
		p.DB.Model(&models.ProjectMember{}).Where("user_id = ? AND project_id = ?", created.User.ID, own).Count(&count)
		return count == 0
	})
	// Give the marker a unique payload so a late service.updated of ownsvc
	// cannot be mistaken for it.
	const markerName = "after-removal-marker"
	marker := eventbus.Event{
		Type:      eventbus.EventServiceUpdated,
		Topic:     eventbus.TopicServices,
		ProjectID: own,
		Payload:   eventbus.ServicePayload{ID: ownSvc.ID, Name: markerName, ProjectID: own},
	}
	p.Bus.Publish(marker)

	isMarker := func(ev eventbus.Event) bool {
		if ev.Type != marker.Type || ev.ProjectID != own {
			return false
		}
		payload, ok := ev.Payload.(map[string]any)
		return ok && payload["name"] == markerName
	}
	deadline := time.Now().Add(2 * time.Second)
	var sawAdminMarker bool
	for time.Now().Before(deadline) {
		select {
		case ev := <-adminEvents:
			if isMarker(ev) {
				sawAdminMarker = true
			}
		case ev := <-memberEvents:
			if isMarker(ev) {
				t.Fatalf("member received an event after removal: %+v", ev)
			}
			expectNoForeignEvents(t, ev, own)
		case <-time.After(100 * time.Millisecond):
			if sawAdminMarker {
				return
			}
		}
	}
	if !sawAdminMarker {
		t.Fatal("admin did not receive the marker event")
	}
}
