package traefik_test

import (
	"context"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/codifystudios/tidefly/internal/plane/infra/traefik"
	"github.com/codifystudios/tidefly/internal/plane/models"
	"github.com/codifystudios/tidefly/internal/plane/platform/config"
)

func TestAllowedAddresses(t *testing.T) {
	tx := open(t).Begin()
	t.Cleanup(func() { tx.Rollback() })
	tx.Unscoped().Where("1 = 1").Delete(&models.Service{})

	for name, protocol := range map[string]string{"web": "http", "db": "tcp"} {
		if err := tx.Create(&models.Service{
			ID: uuid.New(), Name: name, ManifestService: true, Status: models.ServiceStatusRunning,
			ManifestJSON: `{"spec":{"expose":{"domain":"` + name + `.example.org","port":80,"protocol":"` +
				protocol + `","allow":["203.0.113.7/32"]}}}`,
		}).Error; err != nil {
			t.Fatal(err)
		}
	}
	p := traefik.NewProvider(tx, config.TraefikConfig{}, false)
	generate := func() *traefik.TraefikConfig {
		cfg, err := p.Generate(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		return cfg
	}
	only := []string{"203.0.113.7/32"}

	cfg := generate()
	if len(cfg.HTTP.Routers) != 1 || cfg.TCP == nil || len(cfg.TCP.Routers) != 1 {
		t.Fatalf("routers = %+v, %+v", cfg.HTTP.Routers, cfg.TCP)
	}
	for _, r := range cfg.HTTP.Routers {
		m := cfg.HTTP.Middlewares[r.Middlewares[0]]
		if m.IPAllowList == nil || !slices.Equal(m.IPAllowList.SourceRange, only) {
			t.Errorf("web: first middleware of %v = %+v", r.Middlewares, m)
		}
	}
	for _, r := range cfg.TCP.Routers {
		if len(r.Middlewares) != 1 || cfg.TCP.Middlewares[r.Middlewares[0]].IPAllowList == nil ||
			!slices.Equal(cfg.TCP.Middlewares[r.Middlewares[0]].IPAllowList.SourceRange, only) {
			t.Errorf("tcp: router = %+v, middlewares = %+v", r, cfg.TCP.Middlewares)
		}
	}

	// Where the address cannot be seen there is no route at all.
	p.HideClients(func(context.Context) bool { return true })
	if cfg := generate(); len(cfg.HTTP.Routers) != 0 || cfg.TCP != nil {
		t.Errorf("open although the list cannot be checked: %+v, %+v", cfg.HTTP.Routers, cfg.TCP)
	}
}
