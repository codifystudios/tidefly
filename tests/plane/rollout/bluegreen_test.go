package rollout_test

import (
	"context"
	"errors"
	"os"
	"slices"
	"sync"
	"testing"

	"github.com/google/uuid"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"github.com/codifystudios/tidefly/internal/plane/infra/database"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/manifest"
	"github.com/codifystudios/tidefly/internal/plane/models"
	"github.com/codifystudios/tidefly/internal/plane/rollout"
)

// server keeps containers and who answers to the name of the service.
type server struct {
	runtime.Runtime
	// sick is the name of a container that never gets healthy.
	sick string

	mu         sync.Mutex
	containers []runtime.Container
	named      []string
	// namedAtFirstDelete is how many had the name when the first one went.
	namedAtFirstDelete int
	// fewest is the lowest number of containers after a removal.
	fewest int
}

func (s *server) Type() runtime.RuntimeType                               { return runtime.RuntimeDocker }
func (s *server) CreateNetwork(context.Context, string) error             { return nil }
func (s *server) DisconnectNetwork(context.Context, string, string) error { return nil }
func (s *server) StopContainer(context.Context, string, runtime.StopOptions) error {
	return nil
}

func (s *server) JoinNetwork(_ context.Context, name string, l runtime.NetworkLink, _ int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if l.Alias != "" && !slices.Contains(s.named, name) {
		s.named = append(s.named, name)
	}
	return nil
}

func (s *server) GetContainer(_ context.Context, id string) (*runtime.ContainerDetails, error) {
	d := &runtime.ContainerDetails{}
	d.ID, d.Status, d.Health = id, runtime.StatusRunning, "healthy"
	if id == s.sick {
		d.Health = "unhealthy"
	}
	return d, nil
}

func (s *server) ListContainers(context.Context, bool) ([]runtime.Container, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.containers), nil
}

func (s *server) ListAllContainers(ctx context.Context) ([]runtime.Container, error) {
	return s.ListContainers(ctx, true)
}

func (s *server) ImageID(context.Context, string) (string, error) { return "", nil }

func (s *server) CreateContainer(_ context.Context, spec runtime.ContainerSpec) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.containers = append(s.containers, runtime.Container{
		ID: spec.Name, Name: spec.Name, Labels: spec.Labels, Status: runtime.StatusRunning,
	})
	return nil
}

func (s *server) DeleteContainer(_ context.Context, id string, _ bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.namedAtFirstDelete == 0 {
		s.namedAtFirstDelete = len(s.named)
	}
	before := len(s.containers)
	s.containers = slices.DeleteFunc(s.containers, func(c runtime.Container) bool { return c.ID == id })
	if len(s.containers) < before {
		s.fewest = min(s.fewest, len(s.containers))
	}
	return nil
}

func (s *server) PullImage(context.Context, string) error { return nil }

func (s *server) names() []string {
	var names []string
	for _, c := range s.containers {
		names = append(names, c.Name)
	}
	slices.Sort(names)
	return names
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

// serving stores a service and gives it containers under the given names.
func serving(t *testing.T, db *gorm.DB, names ...string) (*models.Service, *server) {
	t.Helper()
	svc := &models.Service{
		ID: uuid.New(), Name: "b" + uuid.NewString()[:8], ManifestService: true, Status: models.ServiceStatusRunning,
	}
	if err := db.Create(svc).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Unscoped().Delete(svc) })
	rt := &server{fewest: len(names)}
	for _, suffix := range names {
		rt.containers = append(rt.containers, container(svc, svc.Name+suffix, ""))
	}
	return svc, rt
}

func container(svc *models.Service, name, slot string) runtime.Container {
	labels := map[string]string{"tidefly.service": svc.Name, "tidefly.service-id": svc.ID.String()}
	if slot != "" {
		labels[manifest.LabelSlot] = slot
	}
	return runtime.Container{ID: name, Name: name, Status: runtime.StatusRunning, Labels: labels}
}

func deploy(db *gorm.DB, rt *server, svc *models.Service, scaling manifest.ResolvedScaling) error {
	resolved := &manifest.ResolvedManifest{Scaling: scaling}
	resolved.Container.Image = "nginx"
	return rollout.BlueGreen(context.Background(), db, rt, nil, svc, resolved)
}

func want(svc *models.Service, suffixes ...string) []string {
	var names []string
	for _, s := range suffixes {
		names = append(names, svc.Name+s)
	}
	slices.Sort(names)
	return names
}

func TestAllReplicasMoveAtOnce(t *testing.T) {
	db := open(t)
	svc, rt := serving(t, db, "", "-2", "-3")
	three := manifest.ResolvedScaling{Replicas: 3}

	if err := deploy(db, rt, svc, three); err != nil {
		t.Fatal(err)
	}
	if got := rt.names(); !slices.Equal(got, want(svc, "-green", "-green-2", "-green-3")) {
		t.Errorf("containers %v", got)
	}
	if rt.namedAtFirstDelete != 3 || svc.ActiveSlotName != "green" {
		t.Errorf("%d had the name before the old ones went, slot %q", rt.namedAtFirstDelete, svc.ActiveSlotName)
	}
	if err := deploy(db, rt, svc, three); err != nil {
		t.Fatal(err)
	}
	if got := rt.names(); !slices.Equal(got, want(svc, "-blue", "-blue-2", "-blue-3")) {
		t.Errorf("second deploy: containers %v", got)
	}
}

func TestOneSickReplicaKeepsTheOldSlot(t *testing.T) {
	db := open(t)
	svc, rt := serving(t, db, "", "-2", "-3")
	rt.sick = svc.Name + "-green-2"

	err := deploy(db, rt, svc, manifest.ResolvedScaling{Replicas: 3})
	if !errors.Is(err, manifest.ErrUnhealthy) {
		t.Fatalf("err = %v", err)
	}
	if got := rt.names(); !slices.Equal(got, want(svc, "", "-2", "-3")) {
		t.Errorf("containers %v", got)
	}
	if len(rt.named) != 0 || svc.ActiveSlotName != "" {
		t.Errorf("named %v, slot %q", rt.named, svc.ActiveSlotName)
	}
}

func TestAutoscaledServiceKeepsItsSize(t *testing.T) {
	db := open(t)
	svc, rt := serving(t, db, "", "-2", "-3", "-4")
	// Left by a deploy that was cut off.
	rt.containers = append(rt.containers, container(svc, svc.Name+"-green-7", "green"))

	scaling := manifest.ResolvedScaling{Replicas: 1}
	scaling.Autoscaling = manifest.ResolvedAutoscaling{Enabled: true, Min: 1, Max: 5}
	if err := deploy(db, rt, svc, scaling); err != nil {
		t.Fatal(err)
	}
	if got := rt.names(); !slices.Equal(got, want(svc, "-green", "-green-2", "-green-3", "-green-4")) {
		t.Errorf("containers %v", got)
	}
}

func TestScaleDownAfterBlueGreen(t *testing.T) {
	db := open(t)
	svc, rt := serving(t, db, "")
	if err := deploy(db, rt, svc, manifest.ResolvedScaling{Replicas: 3}); err != nil {
		t.Fatal(err)
	}
	if err := rollout.RemoveReplica(context.Background(), db, rt, svc, slices.Clone(rt.containers)); err != nil {
		t.Fatal(err)
	}
	if got := rt.names(); !slices.Equal(got, want(svc, "-green", "-green-2")) {
		t.Errorf("containers %v", got)
	}
}
