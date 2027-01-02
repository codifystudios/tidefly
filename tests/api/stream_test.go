package api_test

import (
	"bufio"
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/models"
	"github.com/codifystudios/tidefly/tests/testkit"
)

// follow opens an event stream and returns a function that reads it up to a
// line containing the text.
func follow(t *testing.T, p *testkit.Plane, path string) func(want string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	t.Cleanup(cancel)
	join := "?"
	if strings.Contains(path, "?") {
		join = "&"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		p.URL()+"/api/v1"+path+join+"token="+p.Client.Token(), nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = res.Body.Close() })
	if res.StatusCode != http.StatusOK {
		t.Fatalf("%s: %s", path, res.Status)
	}
	lines := bufio.NewScanner(res.Body)
	return func(want string) string {
		t.Helper()
		for lines.Scan() {
			if strings.Contains(lines.Text(), want) {
				return lines.Text()
			}
		}
		t.Fatalf("%s: %q never came: %v", path, want, lines.Err())
		return ""
	}
}

func TestStreamsOfThePlane(t *testing.T) {
	p := testkit.Start(t)

	events := follow(t, p, "/events/stream")
	events("connected")
	p.Eventually("somebody to listen", p.Runtime.Watched)
	p.Runtime.Emit(runtime.EventStart, "web", nil)
	events("event: container")

	logs := follow(t, p, "/logs/app/stream?level=ERROR&component=stream-test")
	for _, entry := range []models.AppLog{
		{Level: "WARN", Component: "stream-test", Message: "not asked for"},
		{Level: "ERROR", Component: "other", Message: "not asked for either"},
		{Level: "ERROR", Component: "stream-test", Message: "disk is full"},
	} {
		if err := p.DB.Create(&entry).Error; err != nil {
			t.Fatal(err)
		}
	}
	if line := logs("data: "); !strings.Contains(line, "disk is full") {
		t.Errorf("first line of the stream: %s", line)
	}
	got := string(p.Client.Do(http.MethodGet, "/logs/app?level=ERROR&component=stream-test", nil).
		Want(http.StatusOK).Body)
	if !strings.Contains(got, "disk is full") || strings.Contains(got, "not asked for") {
		t.Errorf("app logs: %s", got)
	}
}

func TestStreamsOfAWorker(t *testing.T) {
	p := testkit.Start(t)
	w := p.Worker("edge")
	deploy(t, p, projectOn(t, p.Client, "shop", w.ID()), "web")
	w.Runtime.SetLogs("web", "listening", "!cannot reach the database")

	logs := follow(t, p, "/agent/workers/"+w.ID()+"/containers/web/logs?follow=true")
	logs("listening")
	logs("cannot reach the database")

	url := "ws" + strings.TrimPrefix(p.URL(), "http") + "/api/v1/containers/web/exec?worker=" + w.ID() + "&token=" + p.Client.Token()
	conn, res, err := websocket.DefaultDialer.DialContext(t.Context(), url, nil)
	if err != nil {
		t.Fatalf("exec on the worker: %v, %v", err, res)
	}
	defer func() { _ = conn.Close() }()
	if err := conn.SetReadDeadline(time.Now().Add(10 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if err := conn.WriteMessage(websocket.BinaryMessage, []byte("ls")); err != nil {
		t.Fatal(err)
	}
	_, answer, err := conn.ReadMessage()
	if err != nil || !strings.Contains(string(answer), "web$ ls") {
		t.Errorf("shell: %q, %v", answer, err)
	}
}

func TestSecretsOfAProject(t *testing.T) {
	p := testkit.Start(t)
	shop := project(t, p.Client, "shop")
	base := "/projects/" + shop + "/secrets"
	version := func(value string) int {
		var out struct {
			Version int `json:"version"`
		}
		p.Client.Do(http.MethodPut, base+"/token", map[string]any{"value": value}).Want(http.StatusOK).Into(&out)
		return out.Version
	}
	if first, second := version("one-s3cret"), version("two-s3cret"); second != first+1 {
		t.Errorf("versions %d, %d", first, second)
	}
	p.Client.Do(http.MethodPut, base+"/no%20spaces", map[string]any{"value": "x"}).Want(http.StatusUnprocessableEntity)
	p.Client.Do(http.MethodPut, "/projects/6f9619ff-8b86-4d01-b42d-00cf4fc964ff/secrets/token",
		map[string]any{"value": "x"}).Want(http.StatusNotFound)
	if list := string(p.Client.Do(http.MethodGet, base, nil).Want(http.StatusOK).Body); !strings.Contains(list, `"token"`) ||
		strings.Contains(list, "s3cret") {
		t.Errorf("list: %s", list)
	}

	web := apply(t, p, shop, `apiVersion: tidefly/v1
kind: service
metadata: {name: web}
spec:
  container:
    image: nginx:1.29
    env: [{name: TOKEN, secret: token}]
`)
	p.Client.Do(http.MethodDelete, base+"/token", nil).Want(http.StatusConflict)
	p.Client.Do(http.MethodDelete, "/manifest/"+web.ID, nil).Want(http.StatusNoContent)
	p.Eventually("the service to go", func() bool { return len(p.Runtime.Names()) == 0 })
	p.Client.Do(http.MethodDelete, base+"/token", nil).Want(http.StatusNoContent)
	p.Client.Do(http.MethodDelete, base+"/token", nil).Want(http.StatusNotFound)
}
