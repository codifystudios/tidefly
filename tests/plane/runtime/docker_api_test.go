package runtime_test

import (
	"context"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime/docker"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime/remote"
)

// daemon answers on a socket with what is hard to get a real one to say.
func daemon(t *testing.T) *docker.Runtime {
	t.Helper()
	answers := map[string]string{
		"/containers/json": `[{"Id":"0123456789abcdef","Names":["/a"],"State":"running",` +
			`"Ports":[{"PrivatePort":80,"Type":"tcp"}],"NetworkSettings":{"Networks":{}}}]`,
		"/networks": `[{"Id":"0123456789abcdef","Name":"n","Labels":{"tidefly-plane.managed":"true"},` +
			`"IPAM":{"Config":[{"Subnet":"10.1.0.0/24"}]}}]`,
		// Newer daemons only word a failure in errorDetail.
		"/images/create": `{"status":"pulling"}` + "\n" + `{"errorDetail":{"message":"no space left"}}`,
	}
	return daemonOn(t, func(r *http.Request) string {
		for suffix, body := range answers {
			if strings.HasSuffix(r.URL.Path, suffix) {
				return body
			}
		}
		return ""
	})
}

// daemonOn serves what answer returns for a request.
func daemonOn(t *testing.T, answer func(*http.Request) string) *docker.Runtime {
	t.Helper()
	socket := filepath.Join(t.TempDir(), "s")
	listener, err := (&net.ListenConfig{}).Listen(context.Background(), "unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Api-Version", "1.44")
		if body := answer(r); body != "" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, body)
		}
	})}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })
	rt, err := docker.New(socket, nil)
	if err != nil {
		t.Fatal(err)
	}
	return rt
}

func TestDockerPrunesOnlyUntaggedAndOld(t *testing.T) {
	var asked []string
	rt := daemonOn(t, func(r *http.Request) string {
		if strings.HasSuffix(r.URL.Path, "/images/prune") {
			asked = append(asked, r.URL.Query().Get("filters"))
			return `{}`
		}
		return `[]`
	})
	worker := remote.New(newLoopback(rt), runtime.RuntimeDocker)
	for _, server := range []runtime.Runtime{rt, worker} {
		if _, err := server.PruneImages(context.Background(), time.Unix(1000, 0)); err != nil {
			t.Fatal(err)
		}
	}
	const want = `{"dangling":{"true":true},"until":{"1000":true}}`
	if len(asked) != 2 || asked[0] != want || asked[1] != want {
		t.Errorf("filters %v", asked)
	}
}

func TestDockerAPIAnswers(t *testing.T) {
	rt, ctx := daemon(t), context.Background()

	containers, err := rt.ListContainers(ctx, true)
	if err != nil || len(containers) != 1 || len(containers[0].Ports) != 1 || containers[0].Ports[0].HostIP != "" {
		t.Errorf("unpublished port: %+v, %v", containers, err)
	}
	networks, err := rt.ListNetworks(ctx)
	if err != nil || len(networks) != 1 || len(networks[0].IPAM) != 1 ||
		networks[0].IPAM[0].Subnet != "10.1.0.0/24" || networks[0].IPAM[0].Gateway != "" {
		t.Errorf("network without gateway: %+v, %v", networks, err)
	}
	if err := rt.RefreshImage(ctx, "nginx"); err == nil || !strings.Contains(err.Error(), "no space left") {
		t.Errorf("failed pull: %v", err)
	}
}
