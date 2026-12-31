package traefik_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/codifystudios/tidefly/internal/plane/infra/traefik"
	"github.com/codifystudios/tidefly/internal/plane/models"
	"github.com/codifystudios/tidefly/internal/plane/platform/config"
)

// The route of a database only gets its certificate and leads nowhere.
func TestDatabasesGetNoRouteToThemselves(t *testing.T) {
	tx := open(t).Begin()
	t.Cleanup(func() { tx.Rollback() })
	tx.Unscoped().Where("1 = 1").Delete(&models.Service{})
	if err := tx.Create(&models.Service{
		ID: uuid.New(), Name: "db", ManifestService: true, Status: models.ServiceStatusRunning,
		ManifestJSON: `{"spec":{"expose":{"domain":"db.example.org","port":3306,"protocol":"mysql"}}}`,
	}).Error; err != nil {
		t.Fatal(err)
	}
	cfg, err := traefik.NewProvider(tx, config.TraefikConfig{}, false).Generate(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.HTTP.Routers) != 1 || len(cfg.HTTP.Services) != 0 || cfg.TCP != nil {
		t.Fatalf("routers = %+v, services = %+v", cfg.HTTP.Routers, cfg.HTTP.Services)
	}
	for _, r := range cfg.HTTP.Routers {
		if r.Service != "noop@internal" || r.TLS == nil || r.TLS.CertResolver == "" {
			t.Errorf("router = %+v", r)
		}
	}
}
