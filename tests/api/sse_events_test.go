package api_test

import (
	"bufio"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/models"
	"github.com/codifystudios/tidefly/tests/testkit"
)

type sseEvent struct {
	Event string `json:"event"`
	Data  string `json:"data"`
}

// sseClient reads the container event stream of one signed-in user.
func sseClient(t *testing.T, p *testkit.Plane, token string) <-chan sseEvent {
	t.Helper()
	url := p.URL() + "/api/v1/events/stream?token=" + token
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := (&http.Client{}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		_ = resp.Body.Close()
		t.Fatalf("events/stream returned %d", resp.StatusCode)
	}
	t.Cleanup(func() { _ = resp.Body.Close() })
	if ct := resp.Header.Get("Content-Type"); !strings.Contains(ct, "text/event-stream") {
		t.Fatalf("Content-Type = %q", ct)
	}
	out := make(chan sseEvent, 64)
	go func() {
		scanner := bufio.NewScanner(resp.Body)
		var ev sseEvent
		for scanner.Scan() {
			line := scanner.Text()
			if line == "" {
				if ev.Event != "" {
					out <- ev
				}
				ev = sseEvent{}
				continue
			}
			if strings.HasPrefix(line, "event: ") {
				ev.Event = strings.TrimPrefix(line, "event: ")
			} else if strings.HasPrefix(line, "data: ") {
				ev.Data = strings.TrimPrefix(line, "data: ")
			}
		}
		close(out)
	}()
	return out
}

// expectMemberEvent checks every container event on a member stream against
// their current scope, failing on anything outside the allowed set.
func expectMemberEvent(t *testing.T, ev sseEvent, allowed map[string]bool) {
	t.Helper()
	if ev.Event == "error" {
		t.Fatalf("stream error: %s", ev.Data)
	}
	if ev.Event != "container" {
		return
	}
	var c runtime.ContainerEvent
	if err := json.Unmarshal([]byte(ev.Data), &c); err != nil {
		t.Fatalf("bad container event: %v", err)
	}
	// Every event must belong to an allowed container, never to a foreign
	// or unassigned project, and never arrive after removal.
	if !allowed[c.Name] {
		t.Fatalf("member stream leaked %q event: %+v", c.Name, c)
	}
}

// readContainerEvents waits for container events with the given name, ignoring
// pings and checking leakFn on every delivered container event.
func readContainerEvents(t *testing.T, events <-chan sseEvent, name string, want int, leakFn func(sseEvent)) []runtime.ContainerEvent {
	t.Helper()
	var got []runtime.ContainerEvent
	deadline := time.Now().Add(10 * time.Second)
	for len(got) < want && time.Now().Before(deadline) {
		select {
		case ev, ok := <-events:
			if !ok {
				t.Fatal("event stream closed")
			}
			if leakFn != nil {
				leakFn(ev)
			}
			if ev.Event == "error" {
				t.Fatalf("stream error: %s", ev.Data)
			}
			if ev.Event != "container" {
				continue
			}
			var c runtime.ContainerEvent
			if err := json.Unmarshal([]byte(ev.Data), &c); err != nil {
				t.Fatalf("bad container event: %v", err)
			}
			if c.Name == name {
				got = append(got, c)
			}
		case <-time.After(100 * time.Millisecond):
		}
	}
	if len(got) < want {
		t.Fatalf("got %d events for %q, want %d", len(got), name, want)
	}
	return got
}

// A member only receives live container events of their own projects, while an
// admin receives events for every project and for unassigned containers.
// Removal takes effect on the open stream without reconnecting.
func TestMemberGetsOnlyOwnProjectContainerEvents(t *testing.T) {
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

	adminEvents := sseClient(t, p, p.Client.Token())
	p.Eventually("the admins event watcher", p.Runtime.Watched)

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

	// The member's stream opens after the services exist, so its service-ID
	// fallback knows the services of its own projects.
	memberEvents := sseClient(t, p, login.AccessToken)

	// No container events are emitted by the fake runtime during deploy, so
	// emit one for each deployed service with the labels of its container.
	for _, svc := range []service{ownSvc, otherSvc, globalSvc} {
		p.Runtime.Emit(runtime.EventStart, svc.Name, nil)
	}
	readContainerEvents(t, adminEvents, "ownsvc", 1, nil)
	readContainerEvents(t, adminEvents, "othersvc", 1, nil)
	readContainerEvents(t, adminEvents, "globalsvc", 1, nil)

	allowed := map[string]bool{"ownsvc": true, "legacy-project": true, "own-direct": true}
	checkMember := func(ev sseEvent) {
		expectMemberEvent(t, ev, allowed)
	}
	readContainerEvents(t, memberEvents, "ownsvc", 1, checkMember)

	// Label fallbacks: older releases set tidefly.project_id, and deployments
	// without a project label are known by their service ID.
	p.Runtime.Emit(runtime.EventStart, "legacy-project", map[string]string{
		"tidefly-plane.managed": "true", "tidefly.project_id": own,
	})
	p.Runtime.Emit(runtime.EventStart, "foreign-direct", map[string]string{
		"tidefly.service-id": otherSvc.ID,
	})
	p.Runtime.Emit(runtime.EventStart, "own-direct", map[string]string{
		"tidefly.service-id": ownSvc.ID,
	})
	p.Runtime.Emit(runtime.EventStart, "global-direct", map[string]string{
		"tidefly.service-id": globalSvc.ID,
	})
	p.Runtime.Emit(runtime.EventStart, "unmanaged", map[string]string{
		"tidefly.project": own,
	})
	for _, name := range []string{"legacy-project", "foreign-direct", "own-direct", "global-direct"} {
		readContainerEvents(t, adminEvents, name, 1, nil)
	}
	readContainerEvents(t, memberEvents, "legacy-project", 1, checkMember)
	readContainerEvents(t, memberEvents, "own-direct", 1, checkMember)

	// Removing the member takes effect on the open stream without reconnect:
	// the admin still sees marker events, the member must see none.
	p.Client.Do(http.MethodPut, "/admin/users/"+created.User.ID+"/projects", map[string]any{
		"project_ids": []string{},
	}).Want(http.StatusOK)
	p.Eventually("the membership to be removed", func() bool {
		var count int64
		p.DB.Model(&models.ProjectMember{}).Where("user_id = ? AND project_id = ?", created.User.ID, own).Count(&count)
		return count == 0
	})
	p.Runtime.Emit(runtime.EventStart, "after-removal", map[string]string{
		"tidefly.service-id": ownSvc.ID,
	})
	readContainerEvents(t, adminEvents, "after-removal", 1, nil)
	forbidden := func(ev sseEvent) {
		expectMemberEvent(t, ev, map[string]bool{})
	}
	select {
	case ev, ok := <-memberEvents:
		if !ok {
			t.Fatal("member stream closed")
		}
		forbidden(ev)
		if ev.Event == "container" {
			t.Fatalf("member received a container event after removal: %+v", ev.Data)
		}
	case <-time.After(2 * time.Second):
	}
}
