package api_test

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/manifest"
	"github.com/codifystudios/tidefly/tests/testkit"
)

// events returns the data of every server-sent event, which has to be JSON.
func events(t *testing.T, body []byte) (out []string) {
	t.Helper()
	for line := range strings.Lines(string(body)) {
		data, ok := strings.CutPrefix(strings.TrimSpace(line), "data: ")
		if !ok {
			continue
		}
		if !json.Valid([]byte(data)) {
			t.Errorf("no JSON in an event: %s", data)
		}
		out = append(out, data)
	}
	return out
}

func TestContainerLogs(t *testing.T) {
	p := testkit.Start(t)
	deploy(t, p, project(t, p.Client, "shop"), "web")
	p.Runtime.SetLogs("web", "listening", `!cannot reach "db"`)
	got := events(t, p.Client.Do(http.MethodGet, "/containers/web/logs", nil).Want(http.StatusOK).Body)
	if len(got) != 3 || !strings.Contains(got[0], `"stdout"`) || !strings.Contains(got[1], `"stderr"`) {
		t.Errorf("logs: %q", got)
	}

	// A runtime words its errors with quotes, which must not break the event.
	p.Runtime.SetFailure("ContainerLogs", errors.New(`no logs for "web"`))
	got = events(t, p.Client.Do(http.MethodGet, "/containers/web/logs", nil).Want(http.StatusOK).Body)
	if len(got) != 1 || !strings.Contains(got[0], "no logs for") {
		t.Errorf("error: %q", got)
	}
}

func TestContainerStats(t *testing.T) {
	p := testkit.Start(t)
	deploy(t, p, project(t, p.Client, "shop"), "web")
	p.Runtime.Use(42, 17, 0)

	// The stream never ends, so it is read over HTTP and left.
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		p.URL()+"/api/v1/containers/web/stats?token="+p.Client.Token(), nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	lines := bufio.NewScanner(resp.Body)
	for lines.Scan() && !strings.HasPrefix(lines.Text(), "data: ") {
	}
	if !strings.Contains(lines.Text(), `"cpu_percent":42`) {
		t.Errorf("stats: %q, %v", lines.Text(), lines.Err())
	}

	p.Runtime.SetFailure("ContainerStats", errors.New(`"web" is gone`))
	got := events(t, p.Client.Do(http.MethodGet, "/containers/web/stats", nil).Want(http.StatusOK).Body)
	if len(got) != 1 || !strings.Contains(got[0], "is gone") {
		t.Errorf("error: %q", got)
	}
}

func TestContainerConsole(t *testing.T) {
	p := testkit.Start(t)
	deploy(t, p, project(t, p.Client, "shop"), "web")
	url := "ws" + strings.TrimPrefix(p.URL(), "http") + "/api/v1/containers/web/exec?token="

	_, refused, err := websocket.DefaultDialer.DialContext(t.Context(), url+"wrong", nil)
	if err == nil || refused == nil || refused.StatusCode != http.StatusUnauthorized {
		t.Fatalf("a console without a session: %v", err)
	}
	conn, _, err := websocket.DefaultDialer.DialContext(t.Context(), url+p.Client.Token(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	if err := conn.SetReadDeadline(time.Now().Add(10 * time.Second)); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []int{websocket.TextMessage, websocket.BinaryMessage} {
		if err := conn.WriteMessage(kind, []byte("ls")); err != nil {
			t.Fatal(err)
		}
		got, data, err := conn.ReadMessage()
		if err != nil || got != kind || string(data) != "web$ ls" {
			t.Errorf("console: %d %q %v", got, data, err)
		}
	}
}

func TestContainerLimits(t *testing.T) {
	p := testkit.Start(t)
	web := deploy(t, p, project(t, p.Client, "shop"), "web")
	const path = "/containers/web/resources"
	limits := func(change map[string]any) map[string]any {
		body := map[string]any{"cpu_cores": 1, "memory_mb": 64, "memory_swap_mb": 64, "max_retries": 0}
		for k, v := range change {
			body[k] = v
		}
		return body
	}
	for name, change := range map[string]map[string]any{
		"too little memory":   {"memory_mb": 2},
		"swap below memory":   {"memory_swap_mb": 32},
		"retries for nothing": {"max_retries": 3, "restart_policy": "always"},
		"min above max": {"autoscaling": map[string]any{
			"enabled": true, "min": 3, "max": 2, "metric": "cpu", "target": 70}},
	} {
		if got := p.Client.Do(http.MethodPatch, path, limits(change)); got.Status != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d %s", name, got.Status, got.Body)
		}
	}

	p.Runtime.SetMissingLimits(runtime.LimitMemory)
	p.Client.Do(http.MethodPatch, path, limits(nil)).Want(http.StatusUnprocessableEntity)
	p.Runtime.SetMissingLimits()

	p.Client.Do(http.MethodPatch, path, limits(map[string]any{
		"restart_policy": "on-failure", "max_retries": 4, "replicas": 2, "deploy_strategy": "recreate",
		"autoscaling": map[string]any{"enabled": true, "min": 1, "max": 2, "metric": "cpu", "target": 70},
	})).Want(http.StatusOK)
	got := string(p.Client.Do(http.MethodGet, path, nil).Want(http.StatusOK).Body)
	for _, want := range []string{`"memory_mb":64`, `"deploy_strategy":"recreate"`, `"replicas":2`, `"metric":"cpu"`} {
		if !strings.Contains(got, want) {
			t.Errorf("limits lack %s: %s", want, got)
		}
	}

	// The next container of the service is made from the manifest.
	stored := func() manifest.ScalingSpec {
		var out struct {
			Service struct {
				Manifest string `json:"manifest_json"`
			} `json:"service"`
		}
		p.Client.Do(http.MethodGet, "/manifest/"+web.ID, nil).Want(http.StatusOK).Into(&out)
		var m manifest.ServiceManifest
		if err := json.Unmarshal([]byte(out.Service.Manifest), &m); err != nil || m.Spec.Scaling == nil {
			t.Fatalf("manifest %s: %v", out.Service.Manifest, err)
		}
		return *m.Spec.Scaling
	}
	if s := stored(); s.Restart != "on-failure" || s.MaxRestarts != 4 {
		t.Errorf("the restart policy is lost: %q, %d", s.Restart, s.MaxRestarts)
	}
	p.Client.Do(http.MethodPatch, path, limits(map[string]any{"restart_policy": "no"})).Want(http.StatusOK)
	if s := stored(); s.Restart != "never" || s.MaxRestarts != 0 {
		t.Errorf("stored policy: %q, %d", s.Restart, s.MaxRestarts)
	}
	p.Client.Do(http.MethodPatch, path, limits(map[string]any{"restart_policy": "unless-stopped"})).
		Want(http.StatusOK)
	if s := stored(); s.Restart != "always" {
		t.Errorf("stored policy: %q", s.Restart)
	}
}

// What the runtime refuses to do is not recorded as done.
func TestContainerActionsThatFail(t *testing.T) {
	p := testkit.Start(t)
	web := deploy(t, p, project(t, p.Client, "shop"), "web")
	for method, action := range map[string]string{
		"StopContainer": "stop", "StartContainer": "start", "RestartContainer": "restart",
	} {
		p.Runtime.SetFailure(method, errors.New("runtime is busy"))
		p.Client.Do(http.MethodPost, "/containers/web/"+action, nil).Want(http.StatusInternalServerError)
		p.Runtime.SetFailure(method, nil)
		if action == "stop" && get(p.Client, web.ID).Status != "running" {
			t.Errorf("after a failed stop the service is %s", get(p.Client, web.ID).Status)
		}
	}
	p.Client.Do(http.MethodGet, "/containers/nothing", nil).Want(http.StatusNotFound)
}

func TestContainerHidesProjectSecrets(t *testing.T) {
	p := testkit.Start(t)
	if err := p.Runtime.CreateContainer(t.Context(), runtime.ContainerSpec{
		Name: "vault", Env: []string{"TOKEN=hunter2", "MODE=live"},
		Labels: map[string]string{manifest.LabelSecretEnv: "TOKEN", runtime.LabelServiceID: "vault"},
	}); err != nil {
		t.Fatal(err)
	}
	got := string(p.Client.Do(http.MethodGet, "/containers/vault", nil).Want(http.StatusOK).Body)
	if strings.Contains(got, "hunter2") || !strings.Contains(got, "MODE=live") {
		t.Errorf("container: %s", got)
	}
}
