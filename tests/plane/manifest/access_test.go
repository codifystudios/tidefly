package manifest_test

import (
	"context"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/humatest"
	"github.com/google/uuid"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"github.com/codifystudios/tidefly/internal/plane/infra/database"
	"github.com/codifystudios/tidefly/internal/plane/manifest"
	"github.com/codifystudios/tidefly/internal/plane/middleware"
	"github.com/codifystudios/tidefly/internal/plane/models"
)

// api serves the manifest routes; the bearer token is the ID of the member.
func api(t *testing.T) (humatest.TestAPI, *gorm.DB) {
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

	_, a := humatest.New(t)
	auth := middleware.RequireAuthHuma(a, func(token string) (*middleware.SessionUser, error) {
		return &middleware.SessionUser{UserID: token, Role: string(models.RoleMember)}, nil
	})
	manifest.NewHandler(db, nil, nil, nil, nil, nil, nil, nil).RegisterRoutes(a, huma.Middlewares{auth})
	return a, db
}

func create(t *testing.T, db *gorm.DB, v any) {
	t.Helper()
	if err := db.Create(v).Error; err != nil {
		t.Fatal(err)
	}
}

// member creates a user ID that belongs to a new project.
func member(t *testing.T, db *gorm.DB) (user, project string) {
	t.Helper()
	user, project = uuid.NewString(), uuid.NewString()
	create(t, db, &models.User{ID: user, Email: user + "@example.com", Name: "u", Password: "x", Role: models.RoleMember})
	create(t, db, &models.Project{ID: project, Name: project, NetworkName: project})
	create(t, db, &models.ProjectMember{ProjectID: project, UserID: user, Role: models.RoleMember})
	return user, project
}

func TestServicesOfOtherProjects(t *testing.T) {
	a, db := api(t)
	_, project := member(t, db)
	stranger, _ := member(t, db)

	svc := &models.Service{ID: uuid.New(), Name: uuid.NewString(), ProjectID: project, ManifestService: true}
	create(t, db, svc)
	auth := "Authorization: Bearer " + stranger
	path := "/api/v1/manifest/" + svc.ID.String()

	if body := a.Get("/api/v1/manifest", auth).Body.String(); strings.Contains(body, svc.ID.String()) {
		t.Error("list shows a service of another project")
	}
	for name, code := range map[string]int{
		"get":      a.Get(path, auth).Code,
		"update":   a.Patch(path, auth, map[string]any{}).Code,
		"delete":   a.Delete(path, auth).Code,
		"redeploy": a.Post(path+"/redeploy", auth, map[string]any{}).Code,
		"expose":   a.Put(path+"/expose", auth, map[string]any{"enabled": true}).Code,
		"close":    a.Put(path+"/expose", auth, map[string]any{"enabled": false}).Code,
	} {
		if code != http.StatusNotFound {
			t.Errorf("%s: status = %d, want 404", name, code)
		}
	}
	got := a.Post("/api/v1/manifest", auth, map[string]any{"name": "x", "image": "nginx", "project_id": project})
	if got.Code != http.StatusForbidden {
		t.Errorf("create: status = %d, want 403", got.Code)
	}
}

func TestDeployWithForeignIntegration(t *testing.T) {
	a, db := api(t)
	owner, _ := member(t, db)
	user, project := member(t, db)

	integration := &models.GitIntegration{ID: uuid.NewString(), UserID: owner, Name: "git", Provider: "github"}
	create(t, db, integration)

	got := a.Post("/api/v1/manifest", "Authorization: Bearer "+user, map[string]any{
		"name": uuid.NewString(), "image": "nginx", "project_id": project,
		"git_integration_id": integration.ID,
	})
	if got.Code != http.StatusForbidden {
		t.Errorf("status = %d, want 403: %s", got.Code, got.Body)
	}
}
