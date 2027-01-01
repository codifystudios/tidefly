package api_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/codifystudios/tidefly/tests/testkit"
)

// Routes that the API document does not describe, by who gets past the door.
var (
	adminStreams = []string{
		"GET /api/v1/agent/workers/{id}/containers/{containerID}/logs",
		"GET /api/v1/events/stream",
		"GET /api/v1/logs/app/stream",
		"GET /api/v1/system/traefik-logs",
		"POST /api/v1/backups/postgres/download",
	}
	// A member reaches these for containers of their projects only.
	containerStreams = []string{
		"GET /api/v1/containers/{id}/exec",
		"GET /api/v1/containers/{id}/logs",
		"GET /api/v1/containers/{id}/stats",
	}
	// These prove who calls in their own way, or serve the documentation.
	ownProof = []string{
		"GET /api/v1/auth/traefik", "GET /api/v1/internal/gateway", "GET /api/v1/internal/traefik-config",
		"GET /api/v1/ws", "GET /health", "POST /webhooks/{id}",
		"GET /docs", "GET /openapi-3.0.json", "GET /openapi-3.0.yaml", "GET /openapi.json", "GET /openapi.yaml",
		"GET /schemas/{schema}",
	}
)

func TestRoutesBesideTheDocument(t *testing.T) {
	p := testkit.Start(t)
	member := p.Client.Member("member@example.com")
	documented := operations(t)
	var found []string
	routes, ok := p.Handler.(chi.Routes)
	if !ok {
		t.Fatal("the handler has no routes to walk")
	}
	err := chi.Walk(routes, func(method, path string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		if op := method + " " + path; !slices.Contains(documented, op) {
			found = append(found, op)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(found)
	listed := slices.Concat(adminStreams, containerStreams, ownProof)
	slices.Sort(listed)
	for _, op := range found {
		if !slices.Contains(listed, op) {
			t.Errorf("%s is in no list: decide who may call it", op)
		}
	}
	for _, op := range listed {
		if !slices.Contains(found, op) {
			t.Errorf("%s is listed and not routed", op)
		}
	}
	// Both kinds answer before they start to stream.
	for _, op := range slices.Concat(adminStreams, containerStreams) {
		method, path, _ := strings.Cut(op, " ")
		path = fill(path)
		if got := p.Client.Anonymous().Do(method, path, nil).Status; got != http.StatusUnauthorized {
			t.Errorf("%s without a session: %d", op, got)
		}
		want := http.StatusForbidden
		if slices.Contains(containerStreams, op) {
			want = http.StatusNotFound
		}
		if got := member.Do(method, path, nil).Status; got != want {
			t.Errorf("%s as a member: %d, want %d", op, got, want)
		}
	}
}
