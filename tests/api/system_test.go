package api_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/tests/testkit"
)

func TestSystemOverview(t *testing.T) {
	p := testkit.Start(t)
	if err := p.Runtime.CreateContainer(t.Context(), runtime.ContainerSpec{
		Name: "web", Ports: []runtime.PortBinding{{HostPort: "8080", ContainerPort: 80, Protocol: "tcp"}},
		Labels: map[string]string{runtime.LabelServiceID: "web"},
	}); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/system/health", "/system/info", "/system/metrics"} {
		p.Client.Do(http.MethodGet, path, nil).Want(http.StatusOK)
	}
	if got := string(p.Client.Do(http.MethodGet, "/system/info", nil).Body); !strings.Contains(got, `"apps.test"`) {
		t.Errorf("info: %s", got)
	}
	// Members need the taken ports, not who holds them.
	member := p.Client.Member("member@example.com")
	for c, named := range map[*testkit.Client]bool{p.Client: true, member: false} {
		got := string(c.Do(http.MethodGet, "/system/ports", nil).Want(http.StatusOK).Body)
		if !strings.Contains(got, `8080`) || strings.Contains(got, `"web"`) != named {
			t.Errorf("ports, names %v: %s", named, got)
		}
	}
}

// Nobody plays GitHub here, so the releases cannot be read.
func TestUpdateWithoutGitHub(t *testing.T) {
	p := testkit.Start(t)
	got := p.Client.Do(http.MethodPost, "/admin/system/update", nil)
	if got.Status != http.StatusServiceUnavailable {
		t.Errorf("update: %d %s", got.Status, got.Body)
	}
	p.Client.Do(http.MethodGet, "/system/version", nil).Want(http.StatusOK)
}

// Only the plane and the dashboard are replaced from here.
func TestUpdateWithAnOutdatedAgentOnly(t *testing.T) {
	p := testkit.Start(t)
	testkit.Play(t, "api.github.com", func(w http.ResponseWriter, _ *http.Request) {
		// Older than or the same as whatever the plane under test calls itself.
		_, _ = w.Write([]byte(`[{"tag_name":"v0.0.0","body":"Fixes\n## Docker\nhow to pull","html_url":"u"},{"tag_name":"v9.0.0","draft":true}]`))
	})
	if err := p.Runtime.CreateContainer(t.Context(), runtime.ContainerSpec{
		Name: "tidefly_agent", Image: "ghcr.io/codifystudios/tidefly-agent:0.0.0-rc1",
	}); err != nil {
		t.Fatal(err)
	}
	got := string(p.Client.Do(http.MethodPost, "/admin/system/update", nil).Want(http.StatusOK).Body)
	if strings.Contains(got, "initiated") {
		t.Errorf("nothing can be updated, yet: %s", got)
	}
	version := string(p.Client.Do(http.MethodGet, "/system/version", nil).Want(http.StatusOK).Body)
	if !strings.Contains(version, `"any_update_available":true`) || strings.Contains(version, "how to pull") {
		t.Errorf("version: %s", version)
	}
}

func TestProxyLogs(t *testing.T) {
	p := testkit.Start(t)
	logs := func() []string {
		return events(t, p.Client.Do(http.MethodGet, "/system/traefik-logs?tail=10", nil).Want(http.StatusOK).Body)
	}
	if got := logs(); len(got) != 1 || !strings.Contains(got[0], "proxy container not found") {
		t.Errorf("without a proxy: %q", got)
	}
	if err := p.Runtime.CreateContainer(t.Context(), runtime.ContainerSpec{Name: "tidefly_traefik"}); err != nil {
		t.Fatal(err)
	}
	p.Runtime.SetLogs("tidefly_traefik",
		`{"RequestMethod":"GET","RequestPath":"/a","DownstreamStatus":200,"Duration":2500000}`,
		`{"level":"warn","message":"certificate expires"}`,
		`starting up`,
	)
	got := strings.Join(logs(), "\n")
	for _, want := range []string{
		`"kind":"access"`, `"duration_ms":2.5`, `"msg":"certificate expires"`, `"msg":"starting up"`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("logs lack %s: %s", want, got)
		}
	}
}
