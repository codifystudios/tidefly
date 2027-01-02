package testkit

import (
	"context"
	"encoding/base64"
	"errors"
	"math/rand/v2"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"
	"go.uber.org/fx"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"github.com/codifystudios/tidefly/internal/plane/agent"
	"github.com/codifystudios/tidefly/internal/plane/bootstrap"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/jobs"
	"github.com/codifystudios/tidefly/internal/plane/platform/eventbus"
	"github.com/codifystudios/tidefly/internal/plane/reconciler"
)

// Plane is a running plane with a database of its own.
type Plane struct {
	t       *testing.T
	Runtime *Runtime
	DB      *gorm.DB
	Client  *Client
	// Handler is the router of the plane.
	Handler http.Handler

	Bus        *eventbus.Bus
	jobs       *jobs.Server
	agents     *agent.Server
	reconciler *reconciler.Reconciler
	// Port the workers connect to, and what serves them once one does.
	agentPort string
	workers   sync.Once
	web       sync.Once
	address   string
}

const providerToken = "provider-token"

// Start brings up a plane that lives as long as the test. It is set up with one
// administrator, whom Plane.Client is signed in as.
func Start(t *testing.T) *Plane {
	t.Helper()
	dsn := database(t)
	agentPort := freePort(t)
	for key, value := range map[string]string{
		"APP_ENV": "test", "APP_PORT": "0", "DATABASE_URL": dsn,
		"APP_SECRET_KEY":         "test-secret-key-for-ci-only-32chars",
		"JWT_SECRET":             "test-jwt-secret-for-ci-only-32chars",
		"TIDEFLY_ENCRYPTION_KEY": base64.StdEncoding.EncodeToString(make([]byte, 32)),
		"RUNTIME_TYPE":           "docker", "RUNTIME_SOCKET": "/nowhere/docker.sock",
		"TRAEFIK_ENABLED": "true", "TRAEFIK_BASE_DOMAIN": "apps.test",
		"TRAEFIK_ACME_EMAIL": "admin@example.com", "TRAEFIK_PROVIDER_TOKEN": providerToken,
		"INSTANCE_URL": "https://dashboard.apps.test", "LOGWATCHER_ENABLED": "false",
		// Nothing is sent: the name never resolves.
		"SMTP_HOST": "smtp.invalid", "SMTP_PORT": "465", "SMTP_TLS": "tls", "SMTP_FROM": "noreply@example.com",
		"AGENT_GRPC_PORT": agentPort,
		// Nothing leaves the machine: lookups of releases and images fail.
		"HTTP_PROXY": "http://127.0.0.1:1", "HTTPS_PROXY": "http://127.0.0.1:1",
		// The self-update asks for the runtime of the environment: not this host's.
		"DOCKER_HOST": "unix:///nowhere/docker.sock",
	} {
		t.Setenv(key, value)
	}
	fake := NewRuntime()
	var (
		bus    *eventbus.Bus
		app    *bootstrap.App
		worker *jobs.Server
		db     *gorm.DB
		agents *agent.Server
		rec    *reconciler.Reconciler
	)
	container := fx.New(
		bootstrap.Module(), fx.NopLogger,
		fx.Decorate(func(runtime.Runtime) runtime.Runtime { return fake }),
		fx.Populate(&app, &worker, &db, &agents, &rec, &bus),
	)
	if err := container.Err(); err != nil {
		t.Fatalf("assemble the plane: %v", err)
	}
	start, cancelStart := context.WithTimeout(t.Context(), time.Minute)
	defer cancelStart()
	if err := container.Start(start); err != nil {
		t.Fatalf("start the plane: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- worker.Run(ctx) }()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil && !errors.Is(err, context.Canceled) {
			t.Errorf("run jobs: %v", err)
		}
		stop, cancelStop := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancelStop()
		_ = container.Stop(stop)
		if sql, err := db.DB(); err == nil {
			_ = sql.Close()
		}
	})
	p := &Plane{
		t: t, Runtime: fake, DB: db, Bus: bus, Handler: app.Handler(),
		jobs: worker, agents: agents, reconciler: rec, agentPort: agentPort,
	}
	p.Client = newClient(t, p.Handler)
	p.Client.setup()
	return p
}

// freePort returns a port nobody listens on. It is below those the system hands
// out by itself, so that no server or connection of the test takes it before it
// is listened on.
func freePort(t *testing.T) string {
	t.Helper()
	for range 100 {
		port := strconv.Itoa(20000 + rand.IntN(12000))
		l, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", ":"+port)
		if err == nil {
			_ = l.Close()
			return port
		}
	}
	t.Fatal("no free port")
	return ""
}

// Reconcile runs the control loop until ok, as its rounds would over time.
func (p *Plane) Reconcile(what string, ok func() bool) {
	p.t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- p.reconciler.Run(ctx) }()
	defer func() {
		cancel()
		if err := <-done; err != nil {
			p.t.Errorf("reconcile: %v", err)
		}
	}()
	p.Eventually(what, ok)
}

// URL serves the plane over HTTP, for what a recorded request cannot do.
func (p *Plane) URL() string {
	p.t.Helper()
	p.web.Do(func() {
		server := httptest.NewServer(p.Handler)
		p.address = server.URL
		p.t.Cleanup(server.Close)
	})
	return p.address
}

// database creates an empty database beside the one of DATABASE_URL, so that no
// test sees the rows of another.
func database(t *testing.T) string {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		dsn = os.Getenv("DATABASE_URL")
	}
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	admin, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: gormlogger.Discard})
	if err != nil {
		t.Fatal(err)
	}
	name := "testkit_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	if err := admin.Exec("CREATE DATABASE " + name).Error; err != nil {
		t.Fatal(err)
	}
	// Runs after the plane has stopped: cleanups run last first.
	t.Cleanup(func() {
		admin.Exec("DROP DATABASE IF EXISTS " + name + " WITH (FORCE)")
		if sql, err := admin.DB(); err == nil {
			_ = sql.Close()
		}
	})
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/" + name
	return u.String()
}

// Run queues a job now, as the schedule or an event would, and waits until it
// has succeeded.
func (p *Plane) Run(args river.JobArgs) {
	p.t.Helper()
	queued, err := p.jobs.Client().Insert(p.t.Context(), args, nil)
	if err != nil {
		p.t.Fatalf("queue %s: %v", args.Kind(), err)
	}
	p.Eventually(args.Kind()+" to finish", func() bool {
		job, err := p.jobs.Client().JobGet(p.t.Context(), queued.Job.ID)
		if err != nil {
			p.t.Fatalf("read %s: %v", args.Kind(), err)
		}
		if len(job.Errors) > 0 {
			p.t.Fatalf("%s failed: %s", args.Kind(), job.Errors[0].Error)
		}
		return job.State == rivertype.JobStateCompleted
	})
}

// Eventually waits for what jobs do in the background.
func (p *Plane) Eventually(what string, ok func() bool) {
	p.t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			p.t.Fatalf("waited in vain for %s", what)
		}
		time.Sleep(100 * time.Millisecond)
	}
}
