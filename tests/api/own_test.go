package api_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/tests/testkit"
)

// The same on a worker, also for its logs.
func TestOnlyTideflyContainersOfAWorker(t *testing.T) {
	p := testkit.Start(t)
	w := p.Worker("edge")
	w.Runtime.Foreign("theirs")

	for _, path := range []string{"/containers", "/agent/workers/" + w.ID() + "/containers"} {
		if body := string(p.Client.Do(http.MethodGet, path, nil).Want(http.StatusOK).Body); strings.Contains(body, "theirs") {
			t.Errorf("%s: %s", path, body)
		}
	}
	for _, path := range []string{
		"/containers/theirs?worker=" + w.ID(),
		"/agent/workers/" + w.ID() + "/containers/theirs/logs?follow=false",
	} {
		p.Client.Do(http.MethodGet, path, nil).Want(http.StatusNotFound)
	}
}

// Only what Tidefly made is shown and can be acted on, whoever asks.
func TestOnlyTideflyResourcesExist(t *testing.T) {
	p := testkit.Start(t)
	shop := project(t, p.Client, "shop")
	const text = `apiVersion: tidefly/v1
kind: service
metadata: {name: ours}
spec:
  container: {image: "nginx:1.29"}
`
	svc := apply(t, p, shop, text)
	p.Runtime.Foreign("theirs")

	for _, path := range []string{"/containers", "/images", "/volumes", "/networks", "/dashboard/overview", "/system/ports", "/system/info"} {
		if body := string(p.Client.Do(http.MethodGet, path, nil).Want(http.StatusOK).Body); strings.Contains(body, "theirs") {
			t.Errorf("%s: %s", path, body)
		}
	}
	for _, op := range []string{
		"GET /containers/theirs", "GET /containers/theirs/resources", "POST /containers/theirs/start",
		"POST /containers/theirs/stop", "POST /containers/theirs/restart", "GET /containers/theirs/logs",
		"DELETE /images/theirs:1", "GET /networks/theirs", "GET /networks/theirs/containers",
		"DELETE /networks/theirs", "GET /volumes/theirs/containers", "DELETE /volumes/theirs",
	} {
		method, path, _ := strings.Cut(op, " ")
		if got := p.Client.Do(method, path, nil).Status; got != http.StatusNotFound {
			t.Errorf("%s = %d", op, got)
		}
	}
	if !slices.Contains(p.Runtime.Names(), "theirs") || p.Runtime.State("theirs") != "running" {
		t.Errorf("containers = %v, theirs = %q", p.Runtime.Names(), p.Runtime.State("theirs"))
	}

	// An image of Tidefly that somebody else runs too cannot be removed.
	if err := p.Runtime.CreateContainer(t.Context(), runtime.ContainerSpec{Name: "borrower", Image: "nginx:1.29"}); err != nil {
		t.Fatal(err)
	}
	p.Client.Do(http.MethodDelete, "/images/nginx:1.29?force=true", nil).Want(http.StatusConflict)
	if err := p.Runtime.DeleteContainer(t.Context(), "borrower", true); err != nil {
		t.Fatal(err)
	}

	// What happens to theirs is not reported. Ours follows, so theirs was read.
	p.Eventually("the watcher", p.Runtime.Watched)
	p.Runtime.Emit(runtime.EventOOM, "theirs", nil)
	p.Runtime.Emit(runtime.EventOOM, "ours", nil)
	overview := ""
	p.Eventually("the notification", func() bool {
		overview = string(p.Client.Do(http.MethodGet, "/dashboard/overview", nil).Want(http.StatusOK).Body)
		return strings.Contains(overview, "ran out of memory") || strings.Contains(overview, `"message":`)
	})
	if strings.Contains(overview, "theirs") {
		t.Errorf("notifications: %s", overview)
	}

	// It stays listed once its service is gone, as it stays on disk.
	p.Client.Do(http.MethodDelete, "/manifest/"+svc.ID, nil)
	p.Eventually("the service is gone", func() bool { return !slices.Contains(p.Runtime.Names(), "ours") })
	listed := func() bool {
		return strings.Contains(string(p.Client.Do(http.MethodGet, "/images", nil).Want(http.StatusOK).Body), "nginx:1.29")
	}
	if !listed() {
		t.Error("the image of a deleted service is not listed")
	}
	p.Client.Do(http.MethodDelete, "/images/nginx:1.29", nil).Want(http.StatusNoContent)
	if listed() {
		t.Error("the deleted image is still listed")
	}
}
