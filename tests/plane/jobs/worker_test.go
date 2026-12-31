package jobs_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/manifest"
	"github.com/codifystudios/tidefly/internal/plane/models"
	"github.com/codifystudios/tidefly/internal/plane/nodes"
)

func TestContainersOnAWorkerPublishTheirPort(t *testing.T) {
	svc := &models.Service{ID: uuid.New(), Name: "web", WorkerID: "w"}
	resolved := &manifest.ResolvedManifest{Name: "web", Exposed: true, Labels: map[string]string{}}
	resolved.Expose.Port = 80
	spec := built(t, svc, resolved, "web", "tidefly_shop", false)
	if spec.Expose != nil || len(spec.Ports) != 1 || spec.Ports[0].ContainerPort != 80 || spec.Ports[0].HostPort != "" {
		t.Errorf("expose = %v, ports = %v", spec.Expose, spec.Ports)
	}
	resolved.Exposed = false
	if spec := built(t, svc, resolved, "web", "tidefly_shop", false); len(spec.Ports) != 0 {
		t.Errorf("an internal service publishes %v", spec.Ports)
	}
}

func TestSavedPortsAreThoseOfTheRunningContainers(t *testing.T) {
	db := open(t)
	svc := &models.Service{ID: uuid.New(), Name: "w" + uuid.NewString(), WorkerID: uuid.NewString()}
	create(t, db, svc)
	t.Cleanup(func() { db.Unscoped().Delete(svc) })
	container := func(id uuid.UUID, status runtime.ContainerStatus, ports ...uint16) runtime.Container {
		c := runtime.Container{Status: status, Labels: map[string]string{runtime.LabelServiceID: id.String()}}
		for _, p := range ports {
			// IPv4 and IPv6 are listed apart.
			c.Ports = append(c.Ports, runtime.Port{HostPort: p}, runtime.Port{HostPort: p})
		}
		return c
	}
	stored := func() []int32 {
		var got models.Service
		if err := db.First(&got, "id = ?", svc.ID).Error; err != nil {
			t.Fatal(err)
		}
		return got.WorkerPorts
	}

	before := svc.UpdatedAt
	if err := manifest.SavePorts(context.Background(), db, svc, []runtime.Container{
		container(svc.ID, runtime.StatusRunning, 32002, 0),
		container(svc.ID, runtime.StatusRunning, 32001),
		container(svc.ID, runtime.StatusExited, 32003),
		container(uuid.New(), runtime.StatusRunning, 32004),
	}); err != nil {
		t.Fatal(err)
	}
	if got := stored(); !slices.Equal(got, []int32{32001, 32002}) {
		t.Errorf("ports = %v", got)
	}
	var after models.Service
	if db.First(&after, "id = ?", svc.ID); after.UpdatedAt.Sub(before).Abs() > 1e6 {
		t.Error("saving ports counts as a change of the service")
	}
	if err := manifest.SavePorts(context.Background(), db, svc, nil); err != nil {
		t.Fatal(err)
	}
	if got := stored(); len(got) != 0 {
		t.Errorf("ports of removed containers stay: %v", got)
	}
}

func TestNoFallbackForAWorker(t *testing.T) {
	db := open(t)
	worker := func(status models.WorkerStatus) string {
		w := &models.WorkerNode{ID: uuid.NewString(), Name: uuid.NewString(), Status: status}
		create(t, db, w)
		t.Cleanup(func() { db.Unscoped().Delete(w) })
		return w.ID
	}
	all := nodes.New(db, brokenNetworks{}, nil)
	for name, c := range map[string]struct {
		id   string
		want error
	}{
		"offline": {worker(models.WorkerStatusDisconnected), nodes.ErrOffline},
		"revoked": {worker(models.WorkerStatusRevoked), nodes.ErrGone},
		"deleted": {uuid.NewString(), nodes.ErrGone},
	} {
		if rt, err := all.Runtime(context.Background(), c.id); !errors.Is(err, c.want) || rt != nil {
			t.Errorf("%s: runtime = %v, error = %v", name, rt, err)
		}
	}
	if rt, err := all.Runtime(context.Background(), ""); err != nil || rt == nil {
		t.Errorf("plane: %v", err)
	}
}

// A deploy that was cut off leaves the new slot beside the serving one. Which
// name sorts higher must not decide which of them goes.
func TestOnlyTheServingSlotCounts(t *testing.T) {
	svc := &models.Service{ID: uuid.New(), Name: "web", ActiveSlotName: "green"}
	labeled := func(name, slot string) runtime.Container {
		return runtime.Container{Name: name, Labels: map[string]string{manifest.LabelSlot: slot}}
	}
	current, stale := manifest.Slots(svc, []runtime.Container{
		labeled("web-green", "green"), labeled("web-blue", "blue"), {Name: "web"}, labeled("web-2", "green"),
	})
	names := func(list []runtime.Container) (got []string) {
		for _, c := range list {
			got = append(got, c.Name)
		}
		return got
	}
	if !slices.Equal(names(current), []string{"web-green", "web-2"}) ||
		!slices.Equal(names(stale), []string{"web-blue", "web"}) {
		t.Errorf("current = %v, stale = %v", names(current), names(stale))
	}

	resolved := &manifest.ResolvedManifest{Name: "web", Labels: map[string]string{}}
	if got := built(t, svc, resolved, "web-2", "n", false).Labels[manifest.LabelSlot]; got != "green" {
		t.Errorf("a replica is made for slot %q", got)
	}
}
