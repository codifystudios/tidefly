package api_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/codifystudios/tidefly/internal/plane/models"
	"github.com/codifystudios/tidefly/tests/testkit"
)

type service struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Status    string `json:"status"`
	ProjectID string `json:"project_id"`
	LastError string `json:"last_error"`
	PublicURL string `json:"public_url"`
}

func project(t *testing.T, c *testkit.Client, name string) (id string) {
	t.Helper()
	var out struct {
		ID string `json:"id"`
	}
	c.Do(http.MethodPost, "/projects", map[string]any{"name": name}).Want(http.StatusOK).Into(&out)
	return out.ID
}

func get(c *testkit.Client, id string) service {
	var out struct {
		Service service `json:"service"`
	}
	c.Do(http.MethodGet, "/manifest/"+id, nil).Want(http.StatusOK).Into(&out)
	return out.Service
}

// deploy runs a service and waits until it does.
func deploy(t *testing.T, p *testkit.Plane, projectID, name string) service {
	t.Helper()
	var created struct {
		Service service `json:"service"`
	}
	p.Client.Do(http.MethodPost, "/manifest", map[string]any{
		"name": name, "image": "nginx:1.29", "project_id": projectID,
		"env": []map[string]string{{"name": "GREETING", "value": "hello"}},
	}).Want(http.StatusOK).Into(&created)
	p.Eventually(name+" to run", func() bool {
		s := get(p.Client, created.Service.ID)
		if s.Status == "failed" {
			t.Fatalf("deploy failed: %s", s.LastError)
		}
		return s.Status == "running"
	})
	return get(p.Client, created.Service.ID)
}

func TestServiceFromDeployToDelete(t *testing.T) {
	p := testkit.Start(t)
	shop := project(t, p.Client, "shop")
	web := deploy(t, p, shop, "web")

	spec, ok := p.Runtime.Spec("web")
	if !ok || spec.Image != "nginx:1.29" {
		t.Fatalf("containers = %v, image = %q", p.Runtime.Names(), spec.Image)
	}
	list := p.Client.Do(http.MethodGet, "/containers", nil).Want(http.StatusOK)
	if !strings.Contains(string(list.Body), `"web"`) {
		t.Fatalf("containers: %s", list.Body)
	}
	for _, path := range []string{
		"/containers/web", "/containers/web/resources", "/manifest", "/projects/" + shop,
		"/projects/" + shop + "/containers", "/dashboard/overview", "/images", "/volumes", "/networks",
		"/system/info", "/system/ports", "/system/metrics",
	} {
		p.Client.Do(http.MethodGet, path, nil).Want(http.StatusOK)
	}
	if !slices.Contains(spec.Env, "GREETING=hello") {
		t.Errorf("env = %v", spec.Env)
	}
	for _, step := range []struct{ action, state string }{
		{"stop", "exited"}, {"start", "running"}, {"stop", "exited"}, {"restart", "running"},
	} {
		p.Client.Do(http.MethodPost, "/containers/web/"+step.action, nil).Want(http.StatusOK)
		if got := p.Runtime.State("web"); got != step.state {
			t.Errorf("after %s: %s, want %s", step.action, got, step.state)
		}
	}

	p.Client.Do(http.MethodPatch, "/manifest/"+web.ID, map[string]any{"image": "nginx:1.30"}).Want(http.StatusOK)
	p.Eventually("the new image", func() bool {
		for _, name := range p.Runtime.Names() {
			if s, _ := p.Runtime.Spec(name); s.Image == "nginx:1.30" {
				return get(p.Client, web.ID).Status == "running"
			}
		}
		return false
	})

	p.Client.Do(http.MethodPut, "/manifest/"+web.ID+"/expose",
		map[string]any{"enabled": true, "domain": "web.apps.test", "port": 80}).Want(http.StatusOK)
	p.Eventually("the domain", func() bool {
		body := p.Client.Do(http.MethodGet, "/manifest/"+web.ID, nil).Body
		return strings.Contains(string(body), `https://web.apps.test`)
	})
	if !strings.Contains(p.Client.Gateway(), "Host(`web.apps.test`)") {
		t.Fatalf("the gateway has no route: %s", p.Client.Gateway())
	}
	p.Client.Do(http.MethodPut, "/manifest/"+web.ID+"/expose", map[string]any{"enabled": false}).Want(http.StatusOK)
	p.Eventually("the domain to be closed", func() bool {
		return get(p.Client, web.ID).PublicURL == "" && !strings.Contains(p.Client.Gateway(), "web.apps.test") &&
			get(p.Client, web.ID).Status == "running"
	})

	p.Client.Do(http.MethodDelete, "/projects/"+shop, nil).Want(http.StatusConflict)
	p.Client.Do(http.MethodDelete, "/manifest/"+web.ID, nil).Want(http.StatusNoContent)
	p.Eventually("the containers to go", func() bool { return len(p.Runtime.Names()) == 0 })
	p.Eventually("the service to be gone", func() bool {
		return p.Client.Do(http.MethodGet, "/manifest/"+web.ID, nil).Status == http.StatusNotFound
	})
	p.Client.Do(http.MethodDelete, "/projects/"+shop, nil).Want(http.StatusNoContent)
}

// A member sees and touches what is in their projects, and nothing else.
func TestMembersStayInTheirProjects(t *testing.T) {
	p := testkit.Start(t)
	shop := project(t, p.Client, "shop")
	web := deploy(t, p, shop, "web")
	var integration struct {
		ID string `json:"id"`
	}
	p.Client.Do(http.MethodPost, "/git/integrations",
		map[string]any{"name": "code", "provider": "github", "token": "ghp_x"}).Want(http.StatusOK).Into(&integration)
	p.Client.Do(http.MethodGet, "/templates/redis", nil).Want(http.StatusOK)
	var cache struct {
		Service service `json:"service"`
	}
	p.Client.Do(http.MethodPost, "/manifest/from-template",
		map[string]any{"slug": "mariadb", "project_id": shop,
			"fields": map[string]any{"service_name": "cache", "db_name": "app", "db_user": "app"}}).
		Want(http.StatusOK).Into(&cache)
	p.Eventually("the cache to run", func() bool { return get(p.Client, cache.Service.ID).Status == "running" })
	var details struct {
		Network string `json:"network_name"`
	}
	p.Client.Do(http.MethodGet, "/projects/"+shop, nil).Want(http.StatusOK).Into(&details)
	var volumes []struct {
		Name string `json:"name"`
	}
	p.Client.Do(http.MethodGet, "/volumes", nil).Want(http.StatusOK).Into(&volumes)
	if len(volumes) == 0 || details.Network == "" {
		t.Fatalf("volumes = %v, network = %q", volumes, details.Network)
	}
	network, volume := "/networks/"+details.Network, volumes[0].Name
	var ours struct {
		ID string `json:"id"`
	}
	p.Client.Do(http.MethodPost, "/projects/"+shop+"/webhooks",
		map[string]any{"name": "ours", "trigger_type": "redeploy", "service_id": web.ID}).Want(http.StatusOK).Into(&ours)
	if ours.ID == "" {
		t.Fatal("the webhook has no ID")
	}
	member := p.Client.Member("member@example.com")

	// Neither do lists of what has no name of its own tell them anything.
	for path, name := range map[string]string{
		"/volumes": volume, "/volumes/" + volume + "/containers": "cache", "/networks": details.Network,
	} {
		if !strings.Contains(string(p.Client.Do(http.MethodGet, path, nil).Want(http.StatusOK).Body), name) {
			t.Errorf("%s shows an administrator nothing, so it proves nothing", path)
		}
		if body := member.Do(http.MethodGet, path, nil).Want(http.StatusOK).Body; strings.Contains(string(body), name) {
			t.Errorf("a stranger reads at %s: %s", path, body)
		}
	}

	lists := []string{"/manifest", "/containers?all=true", "/projects", "/images",
		"/images/nginx:1.29/containers", "/dashboard/overview"}
	tells := func(c *testkit.Client, path string) bool {
		body := string(c.Do(http.MethodGet, path, nil).Want(http.StatusOK).Body)
		return strings.Contains(body, `"web"`) || strings.Contains(body, `"shop"`) ||
			strings.Contains(body, `nginx:1.29`)
	}
	for _, path := range lists {
		if !tells(p.Client, path) {
			t.Errorf("%s shows an administrator nothing, so it proves nothing", path)
		}
		if tells(member, path) {
			t.Errorf("a stranger reads at %s", path)
		}
	}

	manifest, webhooks := "/manifest/"+web.ID, "/projects/"+shop+"/webhooks"
	hook := map[string]any{"name": "hook", "trigger_type": "redeploy", "service_id": web.ID}
	limits := map[string]any{"cpu_cores": 1, "memory_mb": 64, "memory_swap_mb": 64, "max_retries": 0}
	template := map[string]any{"slug": "mariadb", "project_id": shop,
		"fields": map[string]any{"service_name": "cache", "db_name": "app", "db_user": "app"}}
	shares := map[string]any{"project_ids": []string{shop}}
	refused := func(method, path string, body any) {
		t.Helper()
		got := member.Do(method, path, body)
		if got.Status != http.StatusForbidden && got.Status != http.StatusNotFound {
			t.Errorf("%s %s answers %d: %s", method, path, got.Status, got.Body)
		}
	}
	refused(http.MethodGet, manifest, nil)
	refused(http.MethodPatch, manifest, map[string]any{"image": "evil:1"})
	refused(http.MethodDelete, manifest, nil)
	refused(http.MethodPut, manifest+"/expose", map[string]any{"enabled": true, "domain": "x.apps.test"})
	refused(http.MethodPost, manifest+"/redeploy", map[string]any{})
	refused(http.MethodPost, "/manifest", map[string]any{"name": "x", "image": "nginx:1.29", "project_id": shop})
	refused(http.MethodPost, "/manifest/from-template", template)
	refused(http.MethodGet, "/containers/web", nil)
	refused(http.MethodGet, "/containers/web/resources", nil)
	refused(http.MethodPatch, "/containers/web/resources", limits)
	refused(http.MethodPost, "/containers/web/stop", nil)
	refused(http.MethodPost, "/containers/web/restart", nil)
	refused(http.MethodGet, "/projects/"+shop, nil)
	refused(http.MethodGet, "/projects/"+shop+"/containers", nil)
	refused(http.MethodGet, "/projects/"+shop+"/secrets", nil)
	refused(http.MethodGet, webhooks, nil)
	refused(http.MethodPost, webhooks, hook)
	refused(http.MethodGet, "/git/integrations/"+integration.ID, nil)
	refused(http.MethodDelete, "/git/integrations/"+integration.ID, nil)
	refused(http.MethodPut, "/git/integrations/"+integration.ID+"/shares", shares)
	refused(http.MethodPost, "/containers/web/start", nil)
	refused(http.MethodGet, "/containers/web/logs", nil)
	refused(http.MethodGet, "/containers/web/stats", nil)
	refused(http.MethodGet, "/containers/web/exec", nil)
	refused(http.MethodGet, webhooks+"/"+ours.ID, nil)
	refused(http.MethodPatch, webhooks+"/"+ours.ID, map[string]any{"active": false})
	refused(http.MethodDelete, webhooks+"/"+ours.ID, nil)
	refused(http.MethodPost, webhooks+"/"+ours.ID+"/rotate", nil)
	refused(http.MethodGet, webhooks+"/"+ours.ID+"/deliveries", nil)
	refused(http.MethodPost, "/git/integrations/"+integration.ID+"/validate", nil)
	refused(http.MethodGet, "/git/integrations/"+integration.ID+"/repositories", nil)
	refused(http.MethodGet, "/git/integrations/"+integration.ID+"/repositories/o/r/branches", nil)
	refused(http.MethodGet, network, nil)
	refused(http.MethodGet, network+"/containers", nil)

	// A project of their own does not open the webhooks of another through it.
	var me struct {
		User struct {
			ID string `json:"id"`
		} `json:"user"`
	}
	member.Do(http.MethodGet, "/auth/me", nil).Want(http.StatusOK).Into(&me)
	other := project(t, p.Client, "other")
	p.Client.Do(http.MethodPut, "/admin/users/"+me.User.ID+"/projects", map[string]any{"project_ids": []string{other}}).
		Want(http.StatusOK)
	theirs := "/projects/" + other + "/webhooks/" + ours.ID
	refused(http.MethodGet, theirs, nil)
	refused(http.MethodPatch, theirs, map[string]any{"active": false})
	refused(http.MethodDelete, theirs, nil)
	refused(http.MethodPost, theirs+"/rotate", nil)
	refused(http.MethodGet, theirs+"/deliveries", nil)
	if names := p.Runtime.Names(); len(names) != 2 || p.Runtime.State("web") != "running" {
		t.Fatalf("containers = %v", names)
	}

	p.Client.Do(http.MethodPut, "/admin/users/"+me.User.ID+"/projects", shares).Want(http.StatusOK)

	member.Do(http.MethodGet, manifest, nil).Want(http.StatusOK)
	member.Do(http.MethodGet, "/containers/web", nil).Want(http.StatusOK)
	member.Do(http.MethodPost, "/containers/web/restart", nil).Want(http.StatusOK)
	member.Do(http.MethodGet, webhooks, nil).Want(http.StatusOK)
	member.Do(http.MethodPost, webhooks, hook).Want(http.StatusOK)
	// Secrets of a project are read by its members and set by administrators.
	member.Do(http.MethodGet, "/projects/"+shop+"/secrets", nil).Want(http.StatusOK)
	member.Do(http.MethodPut, "/projects/"+shop+"/secrets/token", map[string]any{"value": "x"}).
		Want(http.StatusForbidden)
	member.Do(http.MethodPatch, manifest, map[string]any{"image": "nginx:1.30"}).Want(http.StatusOK)
	member.Do(http.MethodPut, manifest+"/expose",
		map[string]any{"enabled": true, "domain": "web.apps.test", "port": 80}).Want(http.StatusOK)
	member.Do(http.MethodPost, manifest+"/redeploy", map[string]any{}).Want(http.StatusOK)
}

func TestMembersDoNotLearnWhereServersAre(t *testing.T) {
	p := testkit.Start(t)
	if err := p.DB.Create(&models.WorkerNode{
		ID: "w1", Name: "edge", LastSeenIP: "203.0.113.7", RegisteredByUserID: "someone",
	}).Error; err != nil {
		t.Fatal(err)
	}
	member := p.Client.Member("member@example.com")
	for c, want := range map[*testkit.Client]bool{p.Client: true, member: false} {
		body := string(c.Do(http.MethodGet, "/agent/workers", nil).Want(http.StatusOK).Body)
		if !strings.Contains(body, "edge") || strings.Contains(body, "203.0.113.7") != want ||
			strings.Contains(body, "someone") != want {
			t.Errorf("administrator %v reads: %s", want, body)
		}
	}
}
