package traefik_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/codifystudios/tidefly/internal/plane/infra/traefik"
	"github.com/codifystudios/tidefly/internal/plane/models"
	"github.com/codifystudios/tidefly/internal/plane/platform/ca"
	"github.com/codifystudios/tidefly/internal/plane/platform/config"
)

// The route of a database only gets its certificate and leads nowhere.
func TestDatabasesGetNoRouteToThemselves(t *testing.T) {
	tx := open(t).Begin()
	t.Cleanup(func() { tx.Rollback() })
	tx.Unscoped().Where("1 = 1").Delete(&models.Service{})
	worker := &models.WorkerNode{ID: uuid.NewString(), Name: "w-" + uuid.NewString()[:8], LastSeenIP: "192.0.2.7"}
	if err := tx.Create(worker).Error; err != nil {
		t.Fatal(err)
	}
	svc := &models.Service{
		ID: uuid.New(), Name: "db", ManifestService: true, Status: models.ServiceStatusRunning,
		ManifestJSON: `{"spec":{"expose":{"domain":"db.example.org","port":3306,"protocol":"mysql"}}}`,
	}
	if err := tx.Create(svc).Error; err != nil {
		t.Fatal(err)
	}
	generate := func() {
		t.Helper()
		p := traefik.NewProvider(tx, config.TraefikConfig{ProviderToken: "secret"}, false)
		p.ReachWorkers(func() (ca.Link, error) { return ca.Link{CertPEM: "c", KeyPEM: "k", CAPEM: "ca"}, nil })
		cfg, err := p.Generate(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		checkCertificateOnly(t, cfg)
	}
	generate()
	// On a worker it is the same: the gateway goes there, Traefik does not.
	svc.WorkerID, svc.WorkerPorts = worker.ID, []int32{20001}
	if err := tx.Save(svc).Error; err != nil {
		t.Fatal(err)
	}
	generate()
}

func checkCertificateOnly(t *testing.T, cfg *traefik.TraefikConfig) {
	t.Helper()
	if len(cfg.HTTP.Routers) != 1 || len(cfg.HTTP.Services) != 0 || cfg.TCP != nil {
		t.Fatalf("routers = %+v, services = %+v", cfg.HTTP.Routers, cfg.HTTP.Services)
	}
	for _, r := range cfg.HTTP.Routers {
		if r.Service != "noop@internal" || r.TLS == nil || r.TLS.CertResolver == "" {
			t.Errorf("router = %+v", r)
		}
	}
}
