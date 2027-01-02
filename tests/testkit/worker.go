package testkit

import (
	"cmp"
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/codifystudios/tidefly/internal/agent/agent"
	"github.com/codifystudios/tidefly/internal/agent/config"
	"github.com/codifystudios/tidefly/internal/agent/update"
)

// Worker is a server with an agent of its own, connected to the plane through
// the tunnel they use for real.
type Worker struct {
	p *Plane
	// Runtime is the one of this server, not of the plane.
	Runtime *Runtime
	Config  *config.Config
	// Version is what the agent says it is, and Update how it replaces itself.
	// Both hold from the next Start.
	Version string
	Update  update.Updater

	stop func()
}

// Worker registers a new server and waits until it is connected.
func (p *Plane) Worker(name string) *Worker {
	p.t.Helper()
	p.serveWorkers()
	dir := p.t.TempDir()
	cfg := &config.Config{}
	cfg.Agent.Name = name
	cfg.Agent.EnvFile = filepath.Join(dir, ".env")
	cfg.Plane.Endpoint = "127.0.0.1:" + p.agentPort
	cfg.Plane.Token = p.Token()
	cfg.Plane.CertFile = filepath.Join(dir, "client.crt")
	cfg.Plane.KeyFile = filepath.Join(dir, "client.key")
	cfg.Plane.CAFile = filepath.Join(dir, "ca.crt")
	cfg.Plane.RetryDelay = 100 * time.Millisecond
	cfg.Runtime.Type = "docker"
	if err := os.WriteFile(cfg.Agent.EnvFile, []byte("PLANE_TOKEN="+cfg.Plane.Token+"\n"), 0o600); err != nil {
		p.t.Fatal(err)
	}
	w := &Worker{p: p, Runtime: NewRuntime(), Config: cfg}
	w.Start()
	return w
}

// Token returns a new token a server can register with.
func (p *Plane) Token() string {
	p.t.Helper()
	var out struct {
		Token string `json:"token"`
	}
	p.Client.Do(http.MethodPost, "/agent/tokens", map[string]any{}).Want(http.StatusOK).Into(&out)
	return out.Token
}

// serveWorkers starts what agents talk to. The plane listens for them only
// once a test has one.
func (p *Plane) serveWorkers() {
	p.t.Helper()
	p.workers.Do(func() {
		p.URL()
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan error, 1)
		go func() { done <- p.agents.Start(ctx) }()
		p.t.Cleanup(func() {
			cancel()
			if err := <-done; err != nil {
				p.t.Errorf("serve workers: %v", err)
			}
		})
	})
	p.t.Setenv("PLANE_HTTP_ENDPOINT", p.address)
}

// ID is the one the server registered under.
func (w *Worker) ID() string {
	id, _ := w.Config.Registration()
	return id
}

// Start runs the agent and waits until the plane has it.
func (w *Worker) Start() {
	w.p.t.Helper()
	a := agent.NewWith(w.Config, cmp.Or(w.Version, "test"), w.Runtime)
	if w.Update != nil {
		a.SetUpdater(w.Update)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- a.Run(ctx) }()
	stopped := false
	w.stop = func() {
		if stopped {
			return
		}
		stopped = true
		cancel()
		if err := <-done; err != nil {
			w.p.t.Errorf("agent: %v", err)
		}
	}
	w.p.t.Cleanup(w.stop)
	w.p.Eventually(w.Config.Agent.Name+" to connect", func() bool {
		select {
		case err := <-done:
			done <- err
			w.p.t.Fatalf("the agent ended: %v", err)
		default:
		}
		return w.ID() != "" && w.p.WorkerStatus(w.ID()) == "connected"
	})
}

// Stop ends the agent, as a server that goes away does.
func (w *Worker) Stop() {
	w.stop()
	w.p.Eventually(w.Config.Agent.Name+" to be gone", func() bool {
		return w.p.WorkerStatus(w.ID()) != "connected"
	})
}

// WorkerStatus is what the plane says about a server, or nothing if it does
// not know it.
func (p *Plane) WorkerStatus(id string) string {
	p.t.Helper()
	var out []struct {
		ID     string `json:"id"`
		Status string `json:"status"`
	}
	p.Client.Do(http.MethodGet, "/agent/workers", nil).Want(http.StatusOK).Into(&out)
	for _, w := range out {
		if strings.EqualFold(w.ID, id) {
			return w.Status
		}
	}
	return ""
}
