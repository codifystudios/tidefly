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
	"github.com/codifystudios/tidefly/internal/plane/nodes"
)

// imageServer is a server with images and containers.
type imageServer struct {
	cleanupRuntime
	images     map[string]string // full reference to ID
	containers []runtime.Container
	pullErr    error
	lookupErr  error
	arrives    string // the ID a pull brings
}

func (s *imageServer) ImageID(_ context.Context, ref string) (string, error) {
	if ref == "" {
		return "", errors.New("no image named")
	}
	return s.images[nodes.ImageRef(ref)], s.lookupErr
}

func (s *imageServer) PullImage(_ context.Context, ref string) error {
	if s.images[nodes.ImageRef(ref)] == "" && s.arrives != "" {
		s.images[nodes.ImageRef(ref)] = s.arrives
	}
	return s.pullErr
}

func (s *imageServer) RefreshImage(_ context.Context, ref string) error {
	s.images[nodes.ImageRef(ref)] = s.arrives
	return nil
}

func (s *imageServer) CreateContainer(ctx context.Context, spec runtime.ContainerSpec) error {
	if err := s.PullImage(ctx, spec.Image); err != nil {
		return err
	}
	return errors.New("no room")
}

func (s *imageServer) ListAllContainers(context.Context) ([]runtime.Container, error) {
	return s.containers, nil
}

func (s *imageServer) DeleteImage(_ context.Context, ref string, force bool) error {
	if force {
		return errors.New("forced")
	}
	s.deleted = append(s.deleted, ref)
	delete(s.images, ref)
	return nil
}

func forgetImages(t *testing.T, db *gorm.DB) {
	t.Helper()
	db.Where("1 = 1").Delete(&models.LoadedImage{})
	t.Cleanup(func() { db.Where("1 = 1").Delete(&models.LoadedImage{}) })
}

func recorded(t *testing.T, db *gorm.DB) map[string]string {
	t.Helper()
	var rows []models.LoadedImage
	if err := db.Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, r := range rows {
		got[r.Ref] = r.ImageID
	}
	return got
}

func TestOnlyWhatTideflyLoadedIsRecorded(t *testing.T) {
	db := open(t)
	forgetImages(t, db)
	ctx := context.Background()
	srv := &imageServer{arrives: "new", images: map[string]string{"docker.io/library/postgres:17": "theirs"}}
	rt := nodes.New(db, srv, nil).Local()

	// There before: neither a pull nor a refresh makes it Tidefly's.
	_ = rt.PullImage(ctx, "postgres:17")
	_ = rt.RefreshImage(ctx, "postgres:17")
	// Missing: recorded under one name, also when the container then fails.
	_ = rt.CreateContainer(ctx, runtime.ContainerSpec{Image: "nginx"})
	_ = rt.PullImage(ctx, "docker.io/library/nginx:latest")
	if got := recorded(t, db); len(got) != 1 || got["docker.io/library/nginx:latest"] != "new" {
		t.Errorf("recorded = %v", got)
	}

	// A refresh of a recorded image keeps it on record, and the one it replaced.
	srv.arrives = "newer"
	_ = rt.RefreshImage(ctx, "nginx")
	if got := recorded(t, db); got["docker.io/library/nginx:latest"] != "newer" || got["new"] != "new" {
		t.Errorf("recorded = %v", got)
	}

	// Whether it was there cannot be told.
	srv.lookupErr = errors.New("runtime unavailable")
	_ = rt.PullImage(ctx, "redis")
	if got := recorded(t, db); len(got) != 2 {
		t.Errorf("recorded = %v", got)
	}
}

func TestCleanupRemovesUnusedImages(t *testing.T) {
	db := open(t)
	forgetImages(t, db)
	workerNode(t, db, "w-img", models.WorkerStatusConnected)
	svc := func(worker, image string) {
		s := &models.Service{
			ID: uuid.New(), Name: "i" + uuid.NewString(), ManifestService: true, WorkerID: worker,
			Status: models.ServiceStatusStopped, ManifestJSON: `{"spec":{"container":{"image":"` + image + `"}}}`,
		}
		create(t, db, s)
		t.Cleanup(func() { db.Unscoped().Delete(s) })
	}
	svc("", "stopped")
	svc("w-img", "elsewhere")

	full := func(name string) string { return "docker.io/library/" + name + ":latest" }
	plane := &imageServer{
		images:     map[string]string{},
		containers: []runtime.Container{{Image: "foreign"}},
	}
	for _, name := range []string{"stopped", "elsewhere", "foreign", "moved", "old"} {
		plane.images[full(name)] = name + "-id"
		create(t, db, &models.LoadedImage{Ref: full(name), ImageID: name + "-id"})
	}
	plane.images[full("moved")] = "someone-else"

	run := func() {
		w := newCleanupWorker(t, db, map[string]runtime.Runtime{"": plane, "w-img": &imageServer{}})
		job := &river.Job[jobs.RuntimeCleanupArgs]{Args: jobs.RuntimeCleanupArgs{OlderThanHours: 24, UnusedImages: true}}
		if err := w.Work(context.Background(), job); err != nil {
			t.Fatal(err)
		}
	}
	run() // only marks
	if len(plane.deleted) != 0 {
		t.Fatalf("deleted at first sight: %v", plane.deleted)
	}
	db.Model(&models.LoadedImage{}).Where("unused_since IS NOT NULL").
		Update("unused_since", time.Now().Add(-48*time.Hour))
	run()

	slices.Sort(plane.deleted)
	if want := []string{full("elsewhere"), full("old")}; !slices.Equal(plane.deleted, want) {
		t.Errorf("deleted = %v, want %v", plane.deleted, want)
	}
	got := recorded(t, db)
	if len(got) != 2 || got[full("stopped")] == "" || got[full("foreign")] == "" {
		t.Errorf("recorded = %v", got)
	}
}

func TestUnreadableManifestRemovesNothing(t *testing.T) {
	db := open(t)
	forgetImages(t, db)
	s := &models.Service{
		ID: uuid.New(), Name: "i" + uuid.NewString(), ManifestService: true, ManifestJSON: `not json`,
	}
	create(t, db, s)
	t.Cleanup(func() { db.Unscoped().Delete(s) })
	past := time.Now().Add(-48 * time.Hour)
	create(t, db, &models.LoadedImage{Ref: "docker.io/library/old:latest", ImageID: "old", UnusedSince: &past})
	plane := &imageServer{images: map[string]string{"docker.io/library/old:latest": "old"}}
	w := newCleanupWorker(t, db, map[string]runtime.Runtime{"": plane})
	job := &river.Job[jobs.RuntimeCleanupArgs]{Args: jobs.RuntimeCleanupArgs{OlderThanHours: 24, UnusedImages: true}}
	if err := w.Work(context.Background(), job); err != nil {
		t.Fatal(err)
	}
	if len(plane.deleted) != 0 {
		t.Errorf("deleted = %v", plane.deleted)
	}
}

func TestImageInUseOnThePlaneStillLeavesAWorker(t *testing.T) {
	db := open(t)
	forgetImages(t, db)
	workerNode(t, db, "w-same", models.WorkerStatusConnected)
	const ref = "docker.io/library/postgres:17"
	past := time.Now().Add(-48 * time.Hour)
	create(t, db, &models.LoadedImage{Ref: ref, ImageID: "pg"})
	create(t, db, &models.LoadedImage{WorkerID: "w-same", Ref: ref, ImageID: "pg", UnusedSince: &past})
	plane := &imageServer{
		images: map[string]string{ref: "pg"}, containers: []runtime.Container{{Image: ""}, {Image: "postgres:17"}},
	}
	worker := &imageServer{images: map[string]string{ref: "pg"}}
	w := newCleanupWorker(t, db, map[string]runtime.Runtime{"": plane, "w-same": worker})
	job := &river.Job[jobs.RuntimeCleanupArgs]{Args: jobs.RuntimeCleanupArgs{OlderThanHours: 24, UnusedImages: true}}
	if err := w.Work(context.Background(), job); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(worker.deleted, []string{ref}) || len(plane.deleted) != 0 {
		t.Errorf("deleted: worker %v, plane %v", worker.deleted, plane.deleted)
	}
	var rows []models.LoadedImage
	db.Find(&rows)
	if len(rows) != 1 || rows[0].WorkerID != "" {
		t.Errorf("rows = %+v", rows)
	}
}
