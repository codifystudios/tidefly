package api_test

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"go.uber.org/fx"

	"github.com/codifystudios/tidefly/internal/plane/bootstrap"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/tests/testkit"
)

func TestWhatDeployingRefuses(t *testing.T) {
	p := testkit.Start(t)
	shop := project(t, p.Client, "shop")
	deploy(t, p, shop, "web")
	const web = "apiVersion: tidefly/v1\nkind: service\nmetadata: {name: web}\nspec: {container: {image: 'nginx:1.29'}}\n"
	post := func(path string, status int, body map[string]any) {
		t.Helper()
		body["project_id"] = shop
		p.Client.Do(http.MethodPost, path, body).Want(status)
	}
	post("/manifest", http.StatusBadRequest, map[string]any{"manifest": web, "manifest_json": "{}"})
	post("/manifest", http.StatusBadRequest, map[string]any{"manifest": "kind: nothing"})
	post("/manifest", http.StatusBadRequest, map[string]any{"git_url": "file:///etc"})
	post("/manifest", http.StatusConflict, map[string]any{"manifest": web})

	from := func(status int, slug string, fields map[string]string) {
		t.Helper()
		post("/manifest/from-template", status, map[string]any{"slug": slug, "fields": fields})
	}
	from(http.StatusNotFound, "nothing", map[string]string{})
	from(http.StatusBadRequest, "mariadb", map[string]string{})
	from(http.StatusConflict, "mariadb", map[string]string{"service_name": "web", "db_name": "app", "db_user": "app"})
}

func TestExposingWhatCannotBe(t *testing.T) {
	p := testkit.Start(t)
	web := deploy(t, p, project(t, p.Client, "shop"), "web")
	expose := "/manifest/" + web.ID + "/expose"
	open := map[string]any{"enabled": true, "domain": "web.apps.test", "port": 80}
	p.Client.Do(http.MethodPut, expose,
		map[string]any{"enabled": true, "domain": "web.apps.test", "port": 80, "allow": []string{"everyone"}}).
		Want(http.StatusBadRequest)
	p.Client.Do(http.MethodPost, "/containers/web/stop", nil).Want(http.StatusOK)
	p.Eventually("the service to stop", func() bool { return get(p.Client, web.ID).Status == "stopped" })
	p.Client.Do(http.MethodPut, expose, open).Want(http.StatusConflict)
}

func TestChangingAProject(t *testing.T) {
	p := testkit.Start(t)
	shop, empty := project(t, p.Client, "shop"), project(t, p.Client, "empty")
	deploy(t, p, shop, "web")
	// Only now, so that the service runs on the plane.
	w := p.Worker("edge")

	var changed struct {
		Name     string `json:"name"`
		WorkerID string `json:"worker_id"`
	}
	p.Client.Do(http.MethodPut, "/projects/"+empty,
		map[string]any{"name": "moved", "description": "d", "worker_id": w.ID()}).Want(http.StatusOK).Into(&changed)
	if changed.Name != "moved" || changed.WorkerID != w.ID() {
		t.Errorf("project: %+v", changed)
	}
	p.Client.Do(http.MethodPut, "/projects/"+empty, map[string]any{"worker_id": "nothing"}).
		Want(http.StatusUnprocessableEntity)
	p.Client.Do(http.MethodPut, "/projects/"+shop, map[string]any{"worker_id": w.ID()}).Want(http.StatusConflict)
	p.Client.Do(http.MethodPut, "/projects/6f9619ff-8b86-4d01-b42d-00cf4fc964ff", map[string]any{"name": "x"}).
		Want(http.StatusNotFound)
}

func TestNetworksAMemberSees(t *testing.T) {
	p := testkit.Start(t)
	shop := project(t, p.Client, "shop")
	deploy(t, p, shop, "web")
	deploy(t, p, project(t, p.Client, "other"), "db")
	var networks []runtime.Network
	p.Client.Do(http.MethodGet, "/networks", nil).Want(http.StatusOK).Into(&networks)
	if len(networks) < 2 {
		t.Fatalf("networks: %+v", networks)
	}
	member := p.Client.Member("member@example.com")
	var all struct {
		Users []struct {
			ID    string `json:"id"`
			Email string `json:"email"`
		} `json:"users"`
	}
	p.Client.Do(http.MethodGet, "/admin/users", nil).Want(http.StatusOK).Into(&all)
	for _, u := range all.Users {
		if u.Email == "member@example.com" {
			p.Client.Do(http.MethodPut, "/admin/users/"+u.ID+"/projects", map[string]any{"project_ids": []string{shop}}).
				Want(http.StatusOK)
		}
	}
	var own []runtime.Network
	member.Do(http.MethodGet, "/networks", nil).Want(http.StatusOK).Into(&own)
	if len(own) != 1 {
		t.Fatalf("networks of the member: %+v", own)
	}
	containers := string(member.Do(http.MethodGet, "/networks/"+own[0].ID+"/containers", nil).Want(http.StatusOK).Body)
	if !strings.Contains(containers, `"web"`) || strings.Contains(containers, `"db"`) {
		t.Errorf("containers on the network: %s", containers)
	}
}

// The plane starts everything it runs beside the API and ends it again.
func TestThePlaneRunsAndStops(t *testing.T) {
	testkit.Start(t)
	t.Setenv("LOGWATCHER_ENABLED", "true")
	t.Setenv("AGENT_GRPC_PORT", "0")
	var app *bootstrap.App
	built := fx.New(bootstrap.Module(), fx.NopLogger,
		fx.Decorate(func(runtime.Runtime) runtime.Runtime { return testkit.NewRuntime() }),
		fx.Populate(&app))
	if err := built.Err(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- app.Run(ctx) }()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("run: %v", err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("the plane does not stop")
	}
}
