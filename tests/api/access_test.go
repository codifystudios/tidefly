package api_test

import (
	"encoding/json"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/codifystudios/tidefly/tests/testkit"
)

// operations lists every operation of the API document, path parameters filled
// with an ID that nothing has.
func operations(t *testing.T) []string {
	t.Helper()
	data, err := os.ReadFile("../../docs/openapi.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Paths map[string]map[string]any `json:"paths"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	var out []string
	for path, methods := range doc.Paths {
		for method := range methods {
			out = append(out, strings.ToUpper(method)+" "+path)
		}
	}
	slices.Sort(out)
	return out
}

func fill(path string) string {
	path = strings.Replace(path, "/templates/{slug}", "/templates/redis", 1)
	parts := strings.Split(path, "/")
	for i, p := range parts {
		if strings.HasPrefix(p, "{") {
			parts[i] = "00000000-0000-4000-8000-000000000000"
		}
	}
	return strings.Join(parts, "/")
}

// open are the operations that answer without a session, each with what proves
// who calls, if anything does.
var open = []string{
	"GET /api/v1/system/health",
	"POST /api/v1/agent/register", // a one-time token
	"POST /api/v1/agent/renew",    // a signature of the worker
	"POST /api/v1/auth/login",
	"POST /api/v1/auth/logout", // the refresh cookie
	"POST /api/v1/auth/refresh",
	"POST /api/v1/auth/register", // the first user only
	"POST /api/v1/setup/admin",   // the first user only
}

// adminOnly are registered behind the admin guard.
var adminOnly = []string{
	"DELETE /api/v1/admin/users/{id}",
	"DELETE /api/v1/agent/workers/{id}",
	"DELETE /api/v1/agent/workers/{id}/permanent",
	"DELETE /api/v1/images/{id}",
	"DELETE /api/v1/networks/{id}",
	"DELETE /api/v1/notifications/acknowledged",
	"DELETE /api/v1/notifications/{id}",
	"DELETE /api/v1/projects/{id}",
	"DELETE /api/v1/projects/{id}/secrets/{name}",
	"DELETE /api/v1/volumes/{id}",
	"GET /api/v1/admin/settings",
	"GET /api/v1/admin/users",
	"GET /api/v1/admin/users/{id}",
	"GET /api/v1/agent/tokens",
	"GET /api/v1/agent/workers/{id}/containers",
	"GET /api/v1/backups",
	"GET /api/v1/backups/config",
	"GET /api/v1/backups/{id}/download",
	"GET /api/v1/logs/app",
	"GET /api/v1/logs/audit",
	"GET /api/v1/notifications",
	"GET /api/v1/notifications/all",
	"GET /api/v1/notifications/count",
	"PATCH /api/v1/admin/settings",
	"PATCH /api/v1/admin/users/{id}",
	"POST /api/v1/admin/domain-check",
	"POST /api/v1/admin/settings/test/{channel}",
	"POST /api/v1/admin/system/update",
	"POST /api/v1/admin/users",
	"POST /api/v1/admin/users/{id}/reset-password",
	"POST /api/v1/agent/tokens",
	"POST /api/v1/backups/config/test",
	"POST /api/v1/backups/postgres",
	"POST /api/v1/backups/{id}/restore",
	"POST /api/v1/notifications/{id}/acknowledge",
	"POST /api/v1/projects",
	"POST /api/v1/agent/workers/{id}/update",
	"PUT /api/v1/admin/users/{id}/projects",
	"PUT /api/v1/backups/config",
	"PUT /api/v1/projects/{id}",
	"PUT /api/v1/projects/{id}/secrets/{name}",
	"PUT /api/v1/volumes/{id}/owner",
}

// scoped look at who owns what they are about. The tests of the projects
// prove it with real objects.
var scoped = []string{
	"DELETE /api/v1/git/integrations/{id}",
	"DELETE /api/v1/manifest/{id}",
	"DELETE /api/v1/projects/{pid}/webhooks/{id}",
	"GET /api/v1/containers/{id}",
	"GET /api/v1/containers/{id}/resources",
	"GET /api/v1/git/integrations/{id}",
	"GET /api/v1/git/integrations/{id}/repositories",
	"GET /api/v1/git/integrations/{id}/repositories/{owner}/{repo}/branches",
	"GET /api/v1/manifest/{id}",
	"GET /api/v1/networks/{id}",
	"GET /api/v1/networks/{id}/containers",
	"GET /api/v1/projects/{id}",
	"GET /api/v1/projects/{id}/containers",
	"GET /api/v1/projects/{id}/secrets",
	"GET /api/v1/projects/{pid}/webhooks",
	"GET /api/v1/projects/{pid}/webhooks/{id}",
	"GET /api/v1/projects/{pid}/webhooks/{id}/deliveries",
	"GET /api/v1/volumes/{id}/containers",
	"PATCH /api/v1/containers/{id}/resources",
	"PATCH /api/v1/manifest/{id}",
	"PATCH /api/v1/projects/{pid}/webhooks/{id}",
	"POST /api/v1/containers/{id}/restart",
	"POST /api/v1/containers/{id}/start",
	"POST /api/v1/containers/{id}/stop",
	"POST /api/v1/git/integrations/{id}/validate",
	"POST /api/v1/manifest",
	"POST /api/v1/manifest/from-template",
	"POST /api/v1/manifest/{id}/redeploy",
	"POST /api/v1/projects/{pid}/webhooks",
	"POST /api/v1/projects/{pid}/webhooks/{id}/rotate",
	"PUT /api/v1/git/integrations/{id}/shares",
	"PUT /api/v1/manifest/{id}/expose",
}

// anyMember answer every signed-in user, with what is theirs.
var anyMember = []string{
	"GET /api/v1/agent/workers",
	"GET /api/v1/auth/me",
	"GET /api/v1/containers",
	"GET /api/v1/dashboard/overview",
	"GET /api/v1/git/integrations",
	"GET /api/v1/images",
	"GET /api/v1/images/{id}/containers",
	"GET /api/v1/manifest",
	"GET /api/v1/networks",
	"GET /api/v1/projects",
	"GET /api/v1/system/info",
	"GET /api/v1/system/metrics",
	"GET /api/v1/system/ports",
	"GET /api/v1/system/version",
	"GET /api/v1/templates",
	"GET /api/v1/templates/{slug}",
	"GET /api/v1/volumes",
	"POST /api/v1/auth/change-password",
	"POST /api/v1/auth/logout-all",
	"POST /api/v1/git/integrations",
}

// Every operation of the API is in one list, so that a new one needs a decision.
func TestWhoMayCallWhat(t *testing.T) {
	p := testkit.Start(t)
	member := p.Client.Member("member@example.com")
	known := operations(t)
	listed := slices.Concat(open, adminOnly, scoped, anyMember)
	slices.Sort(listed)
	if !slices.Equal(listed, known) {
		for _, op := range known {
			if !slices.Contains(listed, op) {
				t.Errorf("%s is in no list: decide who may call it", op)
			}
		}
		for _, op := range listed {
			if !slices.Contains(known, op) {
				t.Errorf("%s is listed and not in the API", op)
			}
		}
		t.Fatalf("%d operations, %d listed", len(known), len(listed))
	}
	for _, op := range known {
		method, path, _ := strings.Cut(op, " ")
		var body any
		if method != http.MethodGet && method != http.MethodDelete {
			body = map[string]any{}
		}
		if slices.Contains(open, op) {
			continue
		}
		if got := p.Client.Anonymous().Do(method, fill(path), body).Status; got != http.StatusUnauthorized {
			t.Errorf("%s without a session: %d", op, got)
		}
		got := member.Do(method, fill(path), body).Status
		switch {
		case slices.Contains(adminOnly, op) && got != http.StatusForbidden:
			t.Errorf("%s as a member: %d, want 403", op, got)
		case slices.Contains(anyMember, op) && (got == http.StatusUnauthorized ||
			got == http.StatusForbidden || got == http.StatusNotFound):
			t.Errorf("%s as a member: %d", op, got)
		}
	}
}
