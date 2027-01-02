package jobs_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"
	"gorm.io/gorm"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/jobs"
	"github.com/codifystudios/tidefly/internal/plane/models"
	"github.com/codifystudios/tidefly/internal/plane/platform/logger"
)

// cleanupRuntime stands in for a plane or worker runtime during cleanup tests.
type cleanupRuntime struct {
	runtime.Runtime
	listed  int
	noPrune error
	volumes []runtime.Volume
	deleted []string
	fail    bool
}

func (r *cleanupRuntime) ListContainers(context.Context, bool) ([]runtime.Container, error) {
	if r.fail {
		return nil, errors.New("runtime unavailable")
	}
	return nil, nil
}

func (r *cleanupRuntime) ListImages(context.Context) ([]runtime.Image, error) {
	r.listed++
	return nil, r.noPrune
}

func (r *cleanupRuntime) DeleteImage(_ context.Context, id string, force bool) error {
	if force {
		return errors.New("forced")
	}
	r.deleted = append(r.deleted, id)
	return nil
}

func (r *cleanupRuntime) ListVolumes(context.Context) ([]runtime.Volume, error) {
	if r.fail {
		return nil, errors.New("runtime unavailable")
	}
	return r.volumes, nil
}

func (r *cleanupRuntime) DeleteVolume(_ context.Context, name string) error {
	r.deleted = append(r.deleted, name)
	return nil
}

func newCleanupWorker(t *testing.T, db *gorm.DB, runtimes map[string]runtime.Runtime) *jobs.RuntimeCleanupWorker {
	t.Helper()
	log, err := logger.New(false, db)
	if err != nil {
		t.Fatal(err)
	}
	return jobs.NewRuntimeCleanupWorker(db, nil, log, runtimes)
}

func cleanupJob() *river.Job[jobs.RuntimeCleanupArgs] {
	return &river.Job[jobs.RuntimeCleanupArgs]{Args: jobs.RuntimeCleanupArgs{
		OlderThanHours: 24, DanglingImages: true, UnusedVolumes: true,
	}}
}

func cleanupVolume(name string) runtime.Volume {
	return runtime.Volume{Name: name, Labels: map[string]string{runtime.LabelServiceID: uuid.NewString()}, CreatedAt: time.Now().Add(-48 * time.Hour)}
}

func workerNode(t *testing.T, db *gorm.DB, id string, status models.WorkerStatus) {
	t.Helper()
	w := &models.WorkerNode{ID: id, Name: id, Status: status}
	create(t, db, w)
	t.Cleanup(func() { db.Unscoped().Delete(w) })
}

// replaced records an untagged image that a newer one of Tidefly took over from.
func replaced(t *testing.T, db *gorm.DB, workerID, id string) {
	t.Helper()
	create(t, db, &models.LoadedImage{
		WorkerID: workerID, Ref: id, ImageID: id, UnusedSince: new(time.Now().Add(-48 * time.Hour)),
	})
	t.Cleanup(func() { db.Delete(&models.LoadedImage{}, "ref = ?", id) })
}

func TestRuntimeCleanupCoversPlaneAndWorkers(t *testing.T) {
	db := open(t)
	workerNode(t, db, "w-ok", models.WorkerStatusConnected)
	workerNode(t, db, "w-fail", models.WorkerStatusConnected)
	workerNode(t, db, "w-off", models.WorkerStatusDisconnected)
	plane := &cleanupRuntime{}
	ok := &cleanupRuntime{}
	failing := &cleanupRuntime{fail: true}
	offline := &cleanupRuntime{}
	for _, id := range []string{"", "w-ok", "w-off"} {
		replaced(t, db, id, "old-"+id)
	}
	w := newCleanupWorker(t, db, map[string]runtime.Runtime{
		"": plane, "w-ok": ok, "w-fail": failing, "w-off": offline,
	})
	if err := w.Work(context.Background(), cleanupJob()); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(plane.deleted, []string{"old-"}) || !slices.Equal(ok.deleted, []string{"old-w-ok"}) ||
		len(offline.deleted) != 0 {
		t.Errorf("deleted: plane %v, worker %v, offline %v", plane.deleted, ok.deleted, offline.deleted)
	}
	if w.Timeout(nil) <= time.Minute {
		t.Errorf("timeout = %v, want longer than River's default minute", w.Timeout(nil))
	}
}

func TestRuntimeCleanupKeepsVolumeOwnerOfOtherServer(t *testing.T) {
	db := open(t)
	workerNode(t, db, "w-1", models.WorkerStatusConnected)
	own := project(t, db)
	other := project(t, db)
	wid := "w-1"
	if err := db.Model(&models.Project{}).Where("id = ?", own).Update("worker_id", &wid).Error; err != nil {
		t.Fatal(err)
	}
	prefix := uuid.NewString()
	workerOwned, local, remoteName := prefix+"-worker-owned", prefix+"-local", prefix+"-remote"
	for _, o := range []models.VolumeOwner{
		{Name: workerOwned, ProjectID: own},
		{Name: local, ProjectID: other},
		{Name: remoteName, ProjectID: own},
	} {
		owner := o
		create(t, db, &owner)
		t.Cleanup(func() { db.Unscoped().Delete(&models.VolumeOwner{}, "name = ?", owner.Name) })
	}
	plane := &cleanupRuntime{volumes: []runtime.Volume{cleanupVolume(workerOwned), cleanupVolume(local)}}
	remote := &cleanupRuntime{volumes: []runtime.Volume{cleanupVolume(remoteName)}}

	w := newCleanupWorker(t, db, map[string]runtime.Runtime{"": plane, "w-1": remote})
	if err := w.Work(context.Background(), cleanupJob()); err != nil {
		t.Fatal(err)
	}
	var owners []models.VolumeOwner
	if err := db.Find(&owners).Error; err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, o := range owners {
		got[o.Name] = o.ProjectID
	}
	if got[workerOwned] != own {
		t.Errorf("owner of worker-owned volume was dropped: %v", got)
	}
	if got[local] != other {
		t.Errorf("owner of another server's volume was dropped: %v", got)
	}
	if _, ok := got[remoteName]; ok {
		t.Errorf("owner of remote volume should be released: %v", got)
	}
}

func TestFailedPruneStillCleansVolumes(t *testing.T) {
	db := open(t)
	replaced(t, db, "", "old-failed")
	name := uuid.NewString()
	plane := &cleanupRuntime{noPrune: errors.New("prune failed"), volumes: []runtime.Volume{cleanupVolume(name)}}
	w := newCleanupWorker(t, db, map[string]runtime.Runtime{"": plane})
	if err := w.Work(context.Background(), cleanupJob()); err != nil {
		t.Fatal(err)
	}
	if len(plane.deleted) != 1 || plane.deleted[0] != name {
		t.Errorf("deleted = %v", plane.deleted)
	}
}

func TestVolumeOwnerFollowsTheProjectLookup(t *testing.T) {
	db := open(t)
	workerNode(t, db, "w-2", models.WorkerStatusConnected)
	for _, c := range []struct {
		name   string
		broken bool
		kept   bool
	}{{name: "deleted project"}, {name: "lookup failed", broken: true, kept: true}} {
		owner := models.VolumeOwner{Name: uuid.NewString(), ProjectID: uuid.NewString()}
		create(t, db, &owner)
		t.Cleanup(func() { db.Unscoped().Delete(&models.VolumeOwner{}, "name = ?", owner.Name) })
		if c.broken {
			err := db.Callback().Query().Before("gorm:query").Register("fail_projects", func(tx *gorm.DB) {
				if tx.Statement.Table == "projects" {
					_ = tx.AddError(errors.New("database unavailable"))
				}
			})
			if err != nil {
				t.Fatal(err)
			}
		}
		remote := &cleanupRuntime{volumes: []runtime.Volume{cleanupVolume(owner.Name)}}
		w := newCleanupWorker(t, db, map[string]runtime.Runtime{"": &cleanupRuntime{}, "w-2": remote})
		if err := w.Work(context.Background(), cleanupJob()); err != nil {
			t.Fatal(err)
		}
		var n int64
		db.Model(&models.VolumeOwner{}).Where("name = ?", owner.Name).Count(&n)
		if (n == 1) != c.kept {
			t.Errorf("%s: kept = %v", c.name, n == 1)
		}
	}
}
