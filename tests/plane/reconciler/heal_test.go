package reconciler_test

import (
	"context"
	"os"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"github.com/codifystudios/tidefly/internal/plane/infra/database"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/models"
	"github.com/codifystudios/tidefly/internal/plane/nodes"
	applogger "github.com/codifystudios/tidefly/internal/plane/platform/logger"
	"github.com/codifystudios/tidefly/internal/plane/reconciler"
	"github.com/codifystudios/tidefly/internal/plane/rollout"
)

// server keeps containers in memory.
type server struct {
	runtime.Runtime
	// during runs while a container is being created.
	during func()
	// env sees the environment of new containers.
	env func([]string)

	mu         sync.Mutex
	containers []runtime.Container
	created    int
}

func (s *server) Type() runtime.RuntimeType                   { return runtime.RuntimeDocker }
func (s *server) CreateNetwork(context.Context, string) error { return nil }
func (s *server) PullImage(context.Context, string) error     { return nil }
func (s *server) StopContainer(context.Context, string, runtime.StopOptions) error {
	return nil
}

func (s *server) GetContainer(context.Context, string) (*runtime.ContainerDetails, error) {
	return &runtime.ContainerDetails{ExitCode: 1}, nil
}

func (s *server) ListContainers(context.Context, bool) ([]runtime.Container, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.containers), nil
}

func (s *server) ListAllContainers(ctx context.Context) ([]runtime.Container, error) {
	return s.ListContainers(ctx, true)
}

func (s *server) DeleteContainer(_ context.Context, id string, _ bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.containers = slices.DeleteFunc(s.containers, func(c runtime.Container) bool { return c.ID == id })
	return nil
}

func (s *server) ImageID(context.Context, string) (string, error) { return "", nil }

func (s *server) CreateContainer(_ context.Context, spec runtime.ContainerSpec) error {
	if s.during != nil {
		s.during()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.created++
	if s.env != nil {
		s.env(spec.Env)
	}
	s.containers = append(s.containers, runtime.Container{
		ID: uuid.NewString(), Name: spec.Name, Labels: spec.Labels, Status: runtime.StatusRunning,
	})
	return nil
}

func open(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		dsn = os.Getenv("DATABASE_URL")
	}
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: gormlogger.Discard})
	if err != nil {
		t.Fatal(err)
	}
	if err := database.Migrate(context.Background(), db); err != nil {
		t.Fatal(err)
	}
	return db
}

// crashed stores a running service whose only container died.
func crashed(t *testing.T, db *gorm.DB) (*models.Service, *server) {
	t.Helper()
	svc := &models.Service{
		ID: uuid.New(), Name: "h" + uuid.NewString(), ManifestService: true, Status: models.ServiceStatusRunning,
		ManifestJSON: `{"apiVersion":"tidefly/v1","kind":"service","metadata":{"name":"web"},"spec":{"container":{"image":"nginx"}}}`,
	}
	if err := db.Create(svc).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Unscoped().Delete(svc) })
	return svc, &server{containers: []runtime.Container{{
		ID: "dead", Name: svc.Name, Status: runtime.StatusExited,
		Labels: map[string]string{"tidefly.service": svc.Name, "tidefly.service-id": svc.ID.String()},
	}}}
}

func newReconciler(t *testing.T, db *gorm.DB, rt runtime.Runtime, locks *rollout.Locks) *reconciler.Reconciler {
	t.Helper()
	log, err := applogger.New(false, db)
	if err != nil {
		t.Fatal(err)
	}
	return reconciler.New(db, nodes.New(db, rt, nil), nil, nil, log, locks, nil)
}

func TestHealsAtOnceCreateOneContainer(t *testing.T) {
	db := open(t)
	svc, rt := crashed(t, db)
	r := newReconciler(t, db, rt, rollout.NewLocks())

	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() {
			if err := r.Heal(context.Background(), svc.ID); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if rt.created != 1 || len(rt.containers) != 1 || rt.containers[0].Status != runtime.StatusRunning {
		t.Errorf("created %d, containers %+v", rt.created, rt.containers)
	}
}

func TestDeleteAndHealDoNotOverlap(t *testing.T) {
	db := open(t)
	svc, rt := crashed(t, db)
	locks := rollout.NewLocks()
	r := newReconciler(t, db, rt, locks)

	// A delete cannot start while a heal creates the container.
	rt.during = func() {
		if unlock, ok := locks.TryLock(svc.ID.String()); ok {
			unlock()
			t.Error("the service is free during a heal")
		}
	}
	if err := r.Heal(context.Background(), svc.ID); err != nil {
		t.Fatal(err)
	}

	// Nor does a heal start during or after a delete.
	rt.containers, rt.created = nil, 0
	unlock := locks.Lock(svc.ID.String())
	if err := r.Heal(context.Background(), svc.ID); err != nil {
		t.Fatal(err)
	}
	if err := db.Delete(svc).Error; err != nil {
		t.Fatal(err)
	}
	unlock()
	if err := r.Heal(context.Background(), svc.ID); err != nil {
		t.Fatal(err)
	}
	if rt.created != 0 {
		t.Errorf("created %d containers for a deleted service", rt.created)
	}
}

func TestStopDuringAHealHolds(t *testing.T) {
	db := open(t)
	svc, rt := crashed(t, db)
	r := newReconciler(t, db, rt, rollout.NewLocks())

	// The user stops the service while the heal waits for the restart policy.
	done := make(chan error)
	go func() { done <- r.Heal(context.Background(), svc.ID) }()
	time.Sleep(500 * time.Millisecond)
	if err := db.Model(&models.Service{}).Where("id = ?", svc.ID).
		Update("status", models.ServiceStatusStopped).Error; err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if rt.created != 0 {
		t.Errorf("a stopped service got %d new containers", rt.created)
	}
}
