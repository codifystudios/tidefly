package traefik_test

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/codifystudios/tidefly/internal/plane/infra/traefik"
	"github.com/codifystudios/tidefly/internal/plane/models"
	"github.com/codifystudios/tidefly/internal/plane/platform/config"
)

func TestTCPServicesAreRoutedOverTLSOnly(t *testing.T) {
	// A transaction, so that no service of another test is listed.
	tx := open(t).Begin()
	t.Cleanup(func() { tx.Rollback() })
	tx.Unscoped().Where("1 = 1").Delete(&models.Service{})

	generate := func(dev bool) *traefik.TraefikConfig {
		cfg, err := traefik.NewProvider(tx, config.TraefikConfig{}, dev).Generate(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		return cfg
	}
	data, err := json.Marshal(generate(false))
	if err != nil {
		t.Fatal(err)
	}
	// Traefik refuses the whole config for an empty map.
	if strings.Contains(string(data), `"tcp"`) {
		t.Errorf("tcp without a tcp service: %s", data)
	}

	domain := uuid.NewString() + ".example.org"
	svc := &models.Service{
		ID: uuid.New(), Name: "db", ManifestService: true, Status: models.ServiceStatusRunning,
		ManifestJSON: `{"spec":{"expose":{"domain":"` + domain + `","port":6379,"protocol":"tcp"}}}`,
	}
	if err := tx.Create(svc).Error; err != nil {
		t.Fatal(err)
	}

	cfg := generate(false)
	if len(upstreams(cfg)) != 0 {
		t.Errorf("http routes = %v", upstreams(cfg))
	}
	if cfg.TCP == nil || len(cfg.TCP.Routers) != 1 {
		t.Fatalf("tcp = %+v", cfg.TCP)
	}
	for _, r := range cfg.TCP.Routers {
		if r.Rule != "HostSNI(`"+domain+"`)" || r.TLS == nil || r.TLS.CertResolver != "letsencrypt" ||
			!slices.Contains(cfg.TLS.Options[r.TLS.Options].ALPNProtocols, "postgresql") {
			t.Errorf("router = %+v", r)
		}
		if got := cfg.TCP.Services[r.Service].LoadBalancer.Servers[0].Address; got != "db:6379" {
			t.Errorf("address = %s", got)
		}
	}

	if cfg := generate(true); cfg.TCP != nil {
		t.Errorf("a route without TLS: %+v", cfg.TCP)
	}
	svc.WorkerID, svc.WorkerPorts = uuid.NewString(), []int32{32001}
	if err := tx.Save(svc).Error; err != nil {
		t.Fatal(err)
	}
	if cfg := generate(false); cfg.TCP != nil {
		t.Errorf("a route to a worker: %+v", cfg.TCP)
	}
}

// A TCP route goes before every web route, so it must not take a foreign name.
func TestTCPServicesCannotTakeOverNames(t *testing.T) {
	tx := open(t).Begin()
	t.Cleanup(func() { tx.Rollback() })
	tx.Unscoped().Where("1 = 1").Delete(&models.Service{})

	for _, domain := range []string{"*", "dashboard.example.org", "a`) || HostSNI(`*"} {
		data, err := json.Marshal(map[string]any{"spec": map[string]any{"expose": map[string]any{
			"domain": domain, "port": 6379, "protocol": "tcp",
		}}})
		if err != nil {
			t.Fatal(err)
		}
		if err := tx.Create(&models.Service{
			ID: uuid.New(), Name: uuid.NewString(), ManifestService: true,
			Status: models.ServiceStatusRunning, ManifestJSON: string(data),
		}).Error; err != nil {
			t.Fatal(err)
		}
	}

	cfg, err := traefik.NewProvider(tx, config.TraefikConfig{BaseDomain: "example.org"}, false).
		Generate(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if cfg.TCP != nil {
		t.Errorf("tcp = %+v", cfg.TCP.Routers)
	}
}
