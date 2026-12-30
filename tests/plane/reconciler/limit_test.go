package reconciler_test

import (
	"context"
	"testing"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/manifest"
	"github.com/codifystudios/tidefly/internal/plane/models"
	"github.com/codifystudios/tidefly/internal/plane/rollout"
)

// limitedServer answers with the state of a container under a restart limit.
type limitedServer struct {
	*server
	state    string
	restarts int
}

func (s limitedServer) GetContainer(context.Context, string) (*runtime.ContainerDetails, error) {
	d := &runtime.ContainerDetails{ExitCode: 1, Restarts: s.restarts}
	d.State = s.state
	return d, nil
}

func TestRestartLimitHolds(t *testing.T) {
	db := open(t)
	for _, c := range []struct {
		name     string
		state    string
		restarts int
		created  int
		status   models.ServiceStatus
	}{
		{name: "gave up", state: "exited", restarts: 3, status: models.ServiceStatusFailed},
		{name: "retrying", state: "restarting", restarts: 1, status: models.ServiceStatusRunning},
		{name: "below the limit", state: "exited", restarts: 1, created: 1, status: models.ServiceStatusRunning},
	} {
		svc, rt := crashed(t, db)
		svc.ManifestJSON = `{"apiVersion":"tidefly/v1","kind":"service","metadata":{"name":"web"},` +
			`"spec":{"container":{"image":"nginx"},"scaling":{"maxRestarts":3}}}`
		if err := db.Save(svc).Error; err != nil {
			t.Fatal(err)
		}
		r := newReconciler(t, db, limitedServer{rt, c.state, c.restarts}, rollout.NewLocks())
		for range 2 {
			if err := r.Heal(context.Background(), svc.ID); err != nil {
				t.Fatal(err)
			}
		}
		var got models.Service
		if err := db.First(&got, "id = ?", svc.ID).Error; err != nil {
			t.Fatal(err)
		}
		if rt.created != c.created || got.Status != c.status {
			t.Errorf("%s: created %d, status %q, %q", c.name, rt.created, got.Status, got.LastError)
		}
	}
}

// mixedServer knows one state per container.
type mixedServer struct {
	*server
	states map[string]runtime.ContainerDetails
}

func (s mixedServer) GetContainer(_ context.Context, id string) (*runtime.ContainerDetails, error) {
	d := s.states[id]
	return &d, nil
}

func TestOneReplicaGivingUpIsSeen(t *testing.T) {
	down := runtime.ContainerDetails{ExitCode: 1, Restarts: 2}
	down.State = string(runtime.StatusExited)
	rt := mixedServer{states: map[string]runtime.ContainerDetails{"b": down}}
	list := []runtime.Container{
		{ID: "a", Status: runtime.StatusRunning},
		{ID: "b", Status: runtime.StatusExited},
		{ID: "c", Status: runtime.StatusRunning},
	}
	if _, gaveUp := manifest.RestartLimit(context.Background(), rt, 2, list); !gaveUp {
		t.Error("the replica that gave up went unseen")
	}
	if _, gaveUp := manifest.RestartLimit(context.Background(), rt, 0, list); gaveUp {
		t.Error("a service without a limit gave up")
	}
}

// A limit does not end a service that should always run: a runtime does not
// bring on-failure containers back after its own restart.
func TestCleanExitUnderALimit(t *testing.T) {
	db := open(t)
	for _, c := range []struct {
		restart string
		created int
		status  models.ServiceStatus
	}{
		{restart: "", created: 1, status: models.ServiceStatusRunning},
		{restart: "on-failure", created: 0, status: models.ServiceStatusStopped},
	} {
		svc, rt := crashed(t, db)
		svc.ManifestJSON = `{"apiVersion":"tidefly/v1","kind":"service","metadata":{"name":"web"},` +
			`"spec":{"container":{"image":"nginx"},"scaling":{"maxRestarts":3,"restart":"` + c.restart + `"}}}`
		if err := db.Save(svc).Error; err != nil {
			t.Fatal(err)
		}
		ended := mixedServer{server: rt, states: map[string]runtime.ContainerDetails{}}
		r := newReconciler(t, db, ended, rollout.NewLocks())
		if err := r.Heal(context.Background(), svc.ID); err != nil {
			t.Fatal(err)
		}
		var got models.Service
		if err := db.First(&got, "id = ?", svc.ID).Error; err != nil {
			t.Fatal(err)
		}
		if rt.created != c.created || got.Status != c.status {
			t.Errorf("restart %q: created %d, status %q, %q", c.restart, rt.created, got.Status, got.LastError)
		}
	}
}
