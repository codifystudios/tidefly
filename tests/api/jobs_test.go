package api_test

import (
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/jobs"
	"github.com/codifystudios/tidefly/internal/plane/models"
	"github.com/codifystudios/tidefly/tests/testkit"
)

// apply deploys a manifest and waits until it runs.
func apply(t *testing.T, p *testkit.Plane, projectID, text string) service {
	t.Helper()
	var created struct {
		Service service `json:"service"`
	}
	p.Client.Do(http.MethodPost, "/manifest", map[string]any{"manifest": text, "project_id": projectID}).
		Want(http.StatusOK).Into(&created)
	p.Eventually("the service to run", func() bool {
		s := get(p.Client, created.Service.ID)
		if s.Status == "failed" {
			t.Fatalf("deploy failed: %s", s.LastError)
		}
		return s.Status == "running"
	})
	return created.Service
}

// notified waits for a notification that says so.
func notified(p *testkit.Plane, what string) {
	p.Eventually("a notification about "+what, func() bool {
		return strings.Contains(string(p.Client.Do(http.MethodGet, "/notifications", nil).Want(http.StatusOK).Body), what)
	})
}

func TestACrashedServiceComesBack(t *testing.T) {
	p := testkit.Start(t)
	deploy(t, p, project(t, p.Client, "shop"), "web")
	p.Eventually("the watcher", p.Runtime.Watched)

	p.Runtime.Crash("web")
	p.Eventually("web to run again", func() bool { return p.Runtime.State("web") == "running" })
	notified(p, "exited")

	p.Runtime.Emit(runtime.EventOOM, "web", nil)
	notified(p, "out of memory")
}

// A container that somebody stops stays stopped.
func TestAStoppedContainerIsLeftAlone(t *testing.T) {
	p := testkit.Start(t)
	deploy(t, p, project(t, p.Client, "shop"), "web")
	p.Eventually("the watcher", p.Runtime.Watched)

	p.Client.Do(http.MethodPost, "/containers/web/stop", nil).Want(http.StatusOK)
	p.Runtime.Emit(runtime.EventStop, "web", nil)
	p.Runtime.Emit(runtime.EventDie, "web", map[string]string{"exitCode": "137"})
	// Longer than the three seconds the plane waits for a stop to be reported.
	time.Sleep(5 * time.Second)
	if got := p.Runtime.State("web"); got != "exited" {
		t.Errorf("web is %q", got)
	}
	if body := p.Client.Do(http.MethodGet, "/notifications", nil).Body; strings.Contains(string(body), "exited") {
		t.Errorf("a stop was taken for a crash: %s", body)
	}
}

const scaled = `apiVersion: tidefly/v1
kind: service
metadata: {name: api}
spec:
  container: {image: "nginx:1.29"}
  scaling:
    autoscaling: {enabled: true, metric: cpu, target: 70, min: 1, max: 2}
  maintenance: {restartCron: "* * * * *"}
`

func TestScalingAndScheduledRestart(t *testing.T) {
	p := testkit.Start(t)
	api := apply(t, p, project(t, p.Client, "shop"), scaled)

	p.Runtime.Use(95, 40, 10)
	p.Run(jobs.AutoscaleArgs{})
	p.Eventually("a second replica", func() bool { return len(p.Runtime.Names()) == 2 })

	p.Run(jobs.RestartTickArgs{})
	p.Eventually("both replicas to restart", func() bool {
		for _, name := range p.Runtime.Names() {
			if p.Runtime.Restarts(name) == 0 {
				return false
			}
		}
		return get(p.Client, api.ID).Status == "running"
	})
}

func TestHousekeeping(t *testing.T) {
	p := testkit.Start(t)
	old := time.Now().AddDate(0, 0, -120)
	for _, row := range []any{
		&models.AppLog{Level: "INFO", Message: "ancient", CreatedAt: old},
		&models.AppLog{Level: "ERROR", Message: "recent", CreatedAt: time.Now()},
		&models.AuditLog{CreatedAt: old},
	} {
		if err := p.DB.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	left := func(message string) (n int64) {
		p.DB.Model(&models.AppLog{}).Where("message = ?", message).Count(&n)
		return n
	}
	p.Run(jobs.RetentionArgs{})
	p.Eventually("the old log to go", func() bool { return left("ancient") == 0 })
	if left("recent") != 1 {
		t.Error("a recent log went with the old ones")
	}

	p.Runtime.Use(97, 92, 95)
	p.Run(jobs.MetricsArgs{})
	notified(p, "High CPU")
	notified(p, "High memory")
	notified(p, "High disk")

	p.Run(jobs.RuntimeHealthArgs{})
	p.Run(jobs.UpdateCheckArgs{})

	// Cleanup takes stopped containers of the plane, and no others.
	deploy(t, p, project(t, p.Client, "shop"), "web")
	for name, labels := range map[string]map[string]string{
		"left":    {runtime.LabelManaged: runtime.LabelTrue},
		"foreign": nil,
	} {
		if err := p.Runtime.CreateContainer(t.Context(), runtime.ContainerSpec{Name: name, Labels: labels}); err != nil {
			t.Fatal(err)
		}
		if err := p.Runtime.StopContainer(t.Context(), name, runtime.StopOptions{}); err != nil {
			t.Fatal(err)
		}
	}
	p.Run(jobs.RuntimeCleanupArgs{StoppedContainers: true, DanglingImages: true})
	if got := p.Runtime.Names(); !slices.Equal(got, []string{"foreign", "web"}) {
		t.Errorf("after cleanup: %v", got)
	}
}

func TestAFailedDeployIsReported(t *testing.T) {
	p := testkit.Start(t)
	shop := project(t, p.Client, "shop")
	p.Runtime.SetFailure("CreateContainer", errors.New("no space left"))
	var created struct {
		Service service `json:"service"`
	}
	p.Client.Do(http.MethodPost, "/manifest", map[string]any{"name": "web", "image": "nginx:1.29", "project_id": shop}).
		Want(http.StatusOK).Into(&created)
	p.Eventually("the failure", func() bool {
		s := get(p.Client, created.Service.ID)
		return s.Status == "failed" && strings.Contains(s.LastError, "no space left")
	})

	// A redeploy after the cause is gone brings it up.
	p.Runtime.SetFailure("CreateContainer", nil)
	p.Client.Do(http.MethodPost, "/manifest/"+created.Service.ID+"/redeploy", map[string]any{}).Want(http.StatusOK)
	p.Eventually("web to run", func() bool { return get(p.Client, created.Service.ID).Status == "running" })
}

func TestBuildFromADockerfile(t *testing.T) {
	p := testkit.Start(t)
	var created struct {
		Service service `json:"service"`
	}
	p.Client.Do(http.MethodPost, "/manifest", map[string]any{
		"name": "app", "dockerfile": "FROM alpine:3\nCMD [\"sleep\", \"infinity\"]\n",
		"project_id": project(t, p.Client, "shop"),
	}).Want(http.StatusOK).Into(&created)
	p.Eventually("the build to run", func() bool {
		s := get(p.Client, created.Service.ID)
		if s.Status == "failed" {
			t.Fatalf("build failed: %s", s.LastError)
		}
		return s.Status == "running"
	})
}
