package access_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
	"go.uber.org/fx"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"github.com/codifystudios/tidefly/internal/plane/auth"
	"github.com/codifystudios/tidefly/internal/plane/bootstrap"
	"github.com/codifystudios/tidefly/internal/plane/infra/database"
	"github.com/codifystudios/tidefly/internal/plane/infra/ingress"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/middleware"
	"github.com/codifystudios/tidefly/internal/plane/models"
	"github.com/codifystudios/tidefly/internal/plane/nodes"
	"github.com/codifystudios/tidefly/internal/plane/platform/ca"
	"github.com/codifystudios/tidefly/internal/plane/platform/config"
	"github.com/codifystudios/tidefly/internal/plane/platform/eventbus"
	"github.com/codifystudios/tidefly/internal/plane/platform/logger"
	"github.com/codifystudios/tidefly/internal/plane/platform/metrics"
	secrets "github.com/codifystudios/tidefly/internal/plane/secret"
)

const secret = "0123456789012345678901234567890123"

// public lists what may be called without a signed-in user.
var public = []string{
	"GET /health",
	"GET /api/v1/system/health",
	"GET /api/v1/setup/status",
	"POST /api/v1/setup/admin",
	"POST /api/v1/auth/register",
	"POST /api/v1/auth/login",
	"POST /api/v1/auth/refresh",
	"POST /api/v1/auth/logout",
	"POST /api/v1/agent/register", // registration token
	"POST /api/v1/agent/renew",    // signature of the worker key
	"POST /webhooks/{id}",         // webhook signature
}

// fake is a runtime with one container carrying labels; any call it does not
// implement fails the test by panicking.
type fake struct {
	runtime.Runtime
	labels map[string]string
}

func (f fake) GetContainer(_ context.Context, id string) (*runtime.ContainerDetails, error) {
	d := &runtime.ContainerDetails{}
	d.ID = id
	d.Labels = f.labels
	d.Name = "secret-name"
	d.Ports = []runtime.Port{{HostPort: 5432}}
	return d, nil
}

func (fake) GetResources(context.Context, string) (*runtime.ResourceConfig, error) {
	return &runtime.ResourceConfig{}, nil
}

func (f fake) ListContainers(context.Context, bool) ([]runtime.Container, error) {
	return []runtime.Container{{ID: "c1", Labels: f.labels}}, nil
}

func (f fake) ListAllContainers(ctx context.Context) ([]runtime.Container, error) {
	return f.ListContainers(ctx, true)
}

func (fake) ListImages(context.Context) ([]runtime.Image, error)     { return nil, nil }
func (fake) ListVolumes(context.Context) ([]runtime.Volume, error)   { return nil, nil }
func (fake) ListNetworks(context.Context) ([]runtime.Network, error) { return nil, nil }
func (fake) Type() runtime.RuntimeType                               { return runtime.RuntimeDocker }

// foreign belongs to a project the caller is not in.
func foreign() fake {
	return fake{labels: map[string]string{"tidefly.project": uuid.NewString()}}
}

// server builds the plane's routes around rt.
func server(t *testing.T, rt runtime.Runtime) (chi.Router, huma.API, *gorm.DB) {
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

	r := chi.NewRouter()
	api := humachi.New(r, huma.DefaultConfig("test", "1"))
	api.UseMiddleware(middleware.InjectHumaContext())
	log, err := logger.New(false, db)
	if err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{Auth: config.AuthConfig{JWTSecret: secret}}
	app := fx.New(
		fx.NopLogger,
		fx.Supply(cfg, db, log, metrics.New(), eventbus.New()),
		fx.Provide(
			func() runtime.Runtime { return rt },
			func() *river.Client[pgx.Tx] { return nil },
			func() *ca.Service { return nil },
			func() *secrets.Store { return nil },
			func() ingress.Adapter { return nil },
			func() *nodes.Nodes { return nodes.New(db, rt, nil) },
		),
		bootstrap.Features(),
		fx.Invoke(func(features bootstrap.FeatureRoutes) {
			bootstrap.Register(api, r, auth.NewJWTService(secret), features.Routes)
		}),
	)
	if err := app.Err(); err != nil {
		t.Fatal(err)
	}
	return r, api, db
}

var param = regexp.MustCompile(`\{[^}]+\}`)

func call(r http.Handler, method, path, token string) int {
	return send(r, method, path, token, "{}")
}

func send(r http.Handler, method, path, token, body string) int {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second) // ends open streams
	defer cancel()
	req := httptest.NewRequestWithContext(ctx, method, param.ReplaceAllString(path, uuid.NewString()),
		strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec.Code
}

func isPublic(method, route string) bool {
	return slices.Contains(public, method+" "+route) || strings.HasPrefix(route, "/docs") ||
		strings.HasPrefix(route, "/openapi") || strings.HasPrefix(route, "/schemas")
}

func TestEveryRouteNeedsAUser(t *testing.T) {
	r, _, _ := server(t, foreign())
	routes := 0
	err := chi.Walk(r, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		routes++
		if isPublic(method, route) {
			return nil
		}
		if code := call(r, method, route, ""); code != http.StatusUnauthorized {
			t.Errorf("%s %s: status = %d without a user", method, route, code)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if routes < 100 {
		t.Fatalf("walked only %d routes", routes)
	}
}

// member returns the token of a user who belongs to no project.
func member(t *testing.T, db *gorm.DB) string {
	t.Helper()
	id := uuid.NewString()
	user := &models.User{ID: id, Email: id + "@example.com", Name: "m", Password: "x", Role: models.RoleMember}
	if err := db.Create(user).Error; err != nil {
		t.Fatal(err)
	}
	token, err := auth.NewJWTService(secret).GenerateAccessToken(id, user.Email, string(user.Role))
	if err != nil {
		t.Fatal(err)
	}
	return token
}

func TestForeignContainersAreHidden(t *testing.T) {
	r, api, db := server(t, foreign())
	token := member(t, db)
	checked := 0
	for path, item := range api.OpenAPI().Paths {
		if !strings.HasPrefix(path, "/api/v1/containers/{id}") {
			continue
		}
		for method, op := range map[string]*huma.Operation{"GET": item.Get, "POST": item.Post, "PATCH": item.Patch} {
			if op == nil {
				continue
			}
			checked++
			body := `{"cpu_cores":0,"memory_mb":0,"memory_swap_mb":0,"max_retries":0}`
			if code := send(r, method, path, token, body); code != http.StatusNotFound {
				t.Errorf("%s %s: status = %d", method, path, code)
			}
		}
	}
	for _, stream := range []string{"logs", "stats", "exec"} {
		checked++
		if code := call(r, "GET", "/api/v1/containers/{id}/"+stream, token); code != http.StatusNotFound {
			t.Errorf("%s: status = %d", stream, code)
		}
	}
	if checked < 9 {
		t.Fatalf("checked only %d container routes", checked)
	}
}

func TestMembersAreNotAdministrators(t *testing.T) {
	r, _, db := server(t, foreign())
	token := member(t, db)
	for _, route := range []string{
		"GET /api/v1/logs/app",
		"GET /api/v1/logs/app/stream",
		"GET /api/v1/logs/audit",
		"GET /api/v1/system/traefik-logs",
		"GET /api/v1/backups",
		"POST /api/v1/backups/postgres/download",
		"GET /api/v1/notifications",
		"GET /api/v1/agent/workers/{id}/containers",
		"GET /api/v1/agent/workers/{id}/containers/{containerID}/logs",
		"POST /api/v1/projects",
		"DELETE /api/v1/projects/{id}",
		"DELETE /api/v1/volumes/{id}",
		"PUT /api/v1/volumes/{id}/owner",
		"GET /api/v1/admin/users",
	} {
		method, path, _ := strings.Cut(route, " ")
		if code := call(r, method, path, token); code != http.StatusForbidden {
			t.Errorf("%s: status = %d, want 403", route, code)
		}
	}
	for _, path := range []string{"/api/v1/projects/{id}", "/api/v1/projects/{id}/containers"} {
		if code := call(r, "GET", path, token); code != http.StatusNotFound {
			t.Errorf("%s: status = %d, want 404", path, code)
		}
	}
}

func TestSignUpIsClosedAfterTheFirstAccount(t *testing.T) {
	_, _, db := server(t, foreign())
	member(t, db)
	_, _, err := auth.NewAuthService(auth.NewStore(db), auth.NewJWTService(secret), auth.NewTokenStore(db)).
		Register(context.Background(), auth.RegisterInput{Name: "x", Email: uuid.NewString() + "@example.com", Password: "long enough"})
	if !errors.Is(err, auth.ErrRegistrationClosed) {
		t.Fatalf("a second account signed itself up: %v", err)
	}
}

// memberRoutes are the routes that do not turn a member without a project away.
// Their handlers filter by membership or show nothing sensitive. A new route
// fails TestMemberRoutesAreKnown until someone decides which side it is on.
var memberRoutes = []string{
	"GET /api/v1/agent/workers",
	"GET /api/v1/auth/me",
	"POST /api/v1/auth/change-password",
	"POST /api/v1/auth/logout",
	"POST /api/v1/auth/logout-all",
	"GET /api/v1/containers",
	"PATCH /api/v1/containers/{id}/resources", // rejected body
	"GET /api/v1/dashboard/overview",
	"GET /api/v1/events/stream", // filtered by access.Scope on every event
	"GET /api/v1/git/integrations",
	"POST /api/v1/git/integrations",
	"PUT /api/v1/git/integrations/{id}/shares",
	"GET /api/v1/images",
	"GET /api/v1/images/{id}/containers",
	"GET /api/v1/manifest",
	"POST /api/v1/manifest/from-template",
	"PUT /api/v1/manifest/{id}/expose", // rejected body
	"GET /api/v1/networks",
	"GET /api/v1/networks/{id}",
	"GET /api/v1/networks/{id}/containers",
	"GET /api/v1/projects",
	"POST /api/v1/projects/{pid}/webhooks",
	"GET /api/v1/system/info",
	"GET /api/v1/system/metrics",
	"GET /api/v1/system/ports",
	"GET /api/v1/system/version",
	"GET /api/v1/templates",
	"GET /api/v1/templates/{slug}",
	"GET /api/v1/volumes",
	"GET /api/v1/volumes/{id}/containers",
	"GET /api/v1/ws",
}

func TestMemberRoutesAreKnown(t *testing.T) {
	r, _, db := server(t, foreign())
	token := member(t, db)
	// turnedAway treats a panic as reached: the handler ran into the fake runtime.
	turnedAway := func(method, route string) (away bool) {
		defer func() { _ = recover() }()
		code := call(r, method, route, token)
		return code == http.StatusForbidden || code == http.StatusNotFound
	}
	err := chi.Walk(r, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		key := method + " " + route
		if isPublic(method, route) || slices.Contains(memberRoutes, key) {
			return nil
		}
		if !turnedAway(method, route) {
			t.Errorf("%s: a member gets through", key)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestMembersReachTheirOwnContainers(t *testing.T) {
	labels := map[string]string{}
	r, _, db := server(t, fake{labels: labels})
	token := member(t, db)
	claims, err := auth.NewJWTService(secret).ValidateAccessToken(token)
	if err != nil {
		t.Fatal(err)
	}
	project := &models.Project{Name: uuid.NewString(), NetworkName: uuid.NewString()}
	if err := db.Create(project).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.ProjectMember{UserID: claims.UserID, ProjectID: project.ID}).Error; err != nil {
		t.Fatal(err)
	}
	service := &models.Service{ID: uuid.New(), Name: uuid.NewString(), ProjectID: project.ID}
	if err := db.Create(service).Error; err != nil {
		t.Fatal(err)
	}

	for key, value := range map[string]string{
		"tidefly.project":    project.ID,
		"tidefly.project_id": project.ID, // set by the agent
		"tidefly.service-id": service.ID.String(),
	} {
		clear(labels)
		labels[key], labels["tidefly-plane.managed"] = value, "true"
		if code := call(r, "GET", "/api/v1/containers/{id}", token); code != http.StatusOK {
			t.Errorf("%s: get = %d", key, code)
		}
		if code := call(r, "GET", "/api/v1/containers/{id}/resources", token); code != http.StatusOK {
			t.Errorf("%s: resources = %d", key, code)
		}
		req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/api/v1/containers", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if !strings.Contains(rec.Body.String(), `"c1"`) {
			t.Errorf("%s: list = %d %s", key, rec.Code, rec.Body)
		}
	}
}

func TestMembersSeePortsWithoutTheirHolders(t *testing.T) {
	r, _, db := server(t, foreign())
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/api/v1/system/ports", nil)
	req.Header.Set("Authorization", "Bearer "+member(t, db))
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	body := rec.Body.String()
	if !strings.Contains(body, "5432") || strings.Contains(body, "secret-name") {
		t.Errorf("ports = %d %s", rec.Code, body)
	}
}

func TestAdministratorsAssignVolumes(t *testing.T) {
	r, _, db := server(t, foreign())
	token, err := auth.NewJWTService(secret).GenerateAccessToken(uuid.NewString(), "a@example.com", "admin")
	if err != nil {
		t.Fatal(err)
	}
	project := &models.Project{Name: uuid.NewString(), NetworkName: uuid.NewString()}
	if err := db.Create(project).Error; err != nil {
		t.Fatal(err)
	}
	volume := uuid.NewString()
	path := "/api/v1/volumes/" + volume + "/owner"
	owner := func() (got models.VolumeOwner) {
		db.Limit(1).Find(&got, "name = ?", volume)
		return got
	}
	for _, c := range []struct {
		body, want string
		status     int
	}{
		{body: `{"project_id":"` + uuid.NewString() + `"}`, status: http.StatusNotFound},
		{body: `{"project_id":"` + project.ID + `"}`, want: project.ID, status: http.StatusNoContent},
		{body: `{"project_id":""}`, status: http.StatusNoContent},
	} {
		req := httptest.NewRequestWithContext(context.Background(), http.MethodPut, path, strings.NewReader(c.body))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != c.status || owner().ProjectID != c.want {
			t.Errorf("%s: status = %d, owner = %q", c.body, rec.Code, owner().ProjectID)
		}
	}

	service := &models.Service{
		ID: uuid.New(), Name: uuid.NewString(), ProjectID: project.ID,
		ManifestJSON: `{"spec":{"container":{"volumes":[{"name":"` + volume + `"}]}}}`,
	}
	if err := db.Create(service).Error; err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPut, path, strings.NewReader(`{"project_id":""}`))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict {
		t.Errorf("volume of a running service released: status = %d", rec.Code)
	}
}
