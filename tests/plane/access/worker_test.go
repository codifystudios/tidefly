package access_test

import (
	"context"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/codifystudios/tidefly/internal/plane/access"
	"github.com/codifystudios/tidefly/internal/plane/models"
	"github.com/codifystudios/tidefly/internal/plane/nodes"
)

// A worker says what its containers are labeled. A member believes that only
// for the projects that run there.
func TestScopeOnAWorker(t *testing.T) {
	_, _, db := server(t, foreign())
	worker := "w-" + uuid.NewString()
	here := &models.Project{ID: uuid.NewString(), Name: "here-" + uuid.NewString(), WorkerID: &worker}
	there := &models.Project{ID: uuid.NewString(), Name: "there-" + uuid.NewString()}
	for _, p := range []*models.Project{here, there} {
		if err := db.Create(p).Error; err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { db.Unscoped().Delete(p) })
	}
	scope, err := access.NewStore(db).ScopeOf(context.Background(), here.ID, there.ID)
	if err != nil {
		t.Fatal(err)
	}
	labeled := func(p *models.Project) map[string]string {
		return map[string]string{"tidefly.project": p.ID, "tidefly-plane.managed": "true"}
	}
	for name, got := range map[string]bool{
		"own project on its worker":       scope.On(worker).Container(labeled(here), nil),
		"plane project on the plane":      scope.On("").Container(labeled(there), nil),
		"plane project claimed by worker": !scope.On(worker).Container(labeled(there), nil),
		"a worker without projects":       !scope.On("other").Container(labeled(here), nil),
	} {
		if !got {
			t.Error(name)
		}
	}
}

func TestOfflineWorkerIsNamed(t *testing.T) {
	_, _, db := server(t, foreign())
	worker := &models.WorkerNode{ID: uuid.NewString(), Name: "away-" + uuid.NewString(), Status: models.WorkerStatusDisconnected}
	if err := db.Create(worker).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Unscoped().Delete(worker) })
	list, unreachable, err := nodes.New(db, foreign(), nil).Containers(context.Background(), true)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].WorkerID != "" || !slices.Contains(unreachable, worker.Name) {
		t.Errorf("containers %+v, unreachable %v", list, unreachable)
	}
}
