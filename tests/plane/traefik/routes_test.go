package traefik_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/codifystudios/tidefly/internal/plane/infra/traefik"
	"github.com/codifystudios/tidefly/internal/plane/models"
	"github.com/codifystudios/tidefly/internal/plane/platform/ca"
	"github.com/codifystudios/tidefly/internal/plane/platform/config"
)

func TestDeployedServicesKeepTheirRoute(t *testing.T) {
	db := open(t)
	const url = "https://web.example.com"
	for name, c := range map[string]struct {
		status      models.ServiceStatus
		url, worker string
		routed      bool
	}{
		"running":             {status: models.ServiceStatusRunning, routed: true},
		"redeploying":         {status: models.ServiceStatusDeploying, url: url, routed: true},
		"redeploy failed":     {status: models.ServiceStatusFailed, url: url, routed: true},
		"first deploy":        {status: models.ServiceStatusDeploying},
		"first deploy failed": {status: models.ServiceStatusFailed},
		"stopped":             {status: models.ServiceStatusStopped, url: url},
		"failed on a worker":  {status: models.ServiceStatusFailed, url: url, worker: uuid.NewString()},
	} {
		domain := uuid.NewString() + ".example.org"
		svc := &models.Service{
			ID: uuid.New(), Name: "r" + uuid.NewString(), ManifestService: true,
			Status: c.status, PublicURL: c.url, WorkerID: c.worker,
			ManifestJSON: `{"spec":{"expose":{"domain":"` + domain + `","port":80}}}`,
		}
		if err := db.Create(svc).Error; err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { db.Unscoped().Delete(svc) })
		cfg, err := traefik.NewProvider(db, config.TraefikConfig{}, false).Generate(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if routed := upstreams(cfg)[domain] == "http://"+svc.Name+":80"; routed != c.routed {
			t.Errorf("%s: routed = %v", name, routed)
		}
	}
}

// upstreams maps the rule of each service route to where it leads.
func upstreams(cfg *traefik.TraefikConfig) map[string]string {
	got := map[string]string{}
	for _, r := range cfg.HTTP.Routers {
		domain, ok := strings.CutPrefix(r.Rule, "Host(`")
		if servers := cfg.HTTP.Services[r.Service].LoadBalancer.Servers; ok && len(servers) > 0 {
			got[strings.TrimSuffix(domain, "`)")] = servers[0].URL
		}
	}
	return got
}

func exposed(t *testing.T, db *gorm.DB, name, domain string) *models.Service {
	t.Helper()
	svc := &models.Service{
		ID: uuid.New(), Name: name, ManifestService: true, Status: models.ServiceStatusRunning,
		ManifestJSON: fmt.Sprintf(`{"spec":{"expose":{"domain":%q,"port":80}}}`, domain),
	}
	if err := db.Create(svc).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Unscoped().Delete(svc) })
	return svc
}

func TestServicesCannotTakeOverRoutes(t *testing.T) {
	db := open(t)
	base := uuid.NewString() + ".example.org"
	dashboard := "dashboard." + base
	exposed(t, db, "tidefly-backend", "one."+base)
	exposed(t, db, "tidefly-api", "two."+base)
	exposed(t, db, "traefik-dashboard", "three."+base)
	exposed(t, db, "inj"+uuid.NewString(), "a."+base+"`) || PathPrefix(`/")
	exposed(t, db, "own"+uuid.NewString(), strings.ToUpper(dashboard))
	first := exposed(t, db, "first"+uuid.NewString(), "dup."+base)
	exposed(t, db, "second"+uuid.NewString(), "DUP."+base)

	cfg, err := traefik.NewProvider(db, config.TraefikConfig{Enabled: true, BaseDomain: base}, false).
		Generate(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range cfg.HTTP.Routers {
		if strings.Contains(r.Rule, "||") && !strings.Contains(r.Rule, dashboard) {
			t.Errorf("rule changed by a domain: %s", r.Rule)
		}
	}
	if got := cfg.HTTP.Services["tidefly-backend-svc"].LoadBalancer.Servers[0].URL; got != "http://tidefly_backend:8181" {
		t.Errorf("backend = %s", got)
	}
	if cfg.HTTP.Routers["tidefly-api"].Service != "tidefly-backend-svc" {
		t.Errorf("api router = %+v", cfg.HTTP.Routers["tidefly-api"])
	}
	// The plane serves the dashboard, and webhooks and /health arrive on its host.
	if r := cfg.HTTP.Routers["tidefly-ui"]; r.Rule != "Host(`"+dashboard+"`)" || r.Service != "tidefly-backend-svc" {
		t.Errorf("dashboard router = %+v", r)
	}
	got := upstreams(cfg)
	if got[dashboard] != "http://tidefly_backend:8181" {
		t.Errorf("dashboard leads to %s", got[dashboard])
	}
	if got["dup."+base] != "http://"+first.Name+":80" {
		t.Errorf("a second service took the domain: %s", got["dup."+base])
	}
}

// The session cookie only reaches the dashboard host, so Traefik's dashboard lives there too.
func TestTraefikDashboardIsOnTheDashboardHost(t *testing.T) {
	// A transaction keeps the setting away from other tests.
	tx := open(t).Begin()
	t.Cleanup(func() { tx.Rollback() })
	tx.Unscoped().Where("1 = 1").Delete(&models.SystemSettings{})
	if err := tx.Create(&models.SystemSettings{TraefikDashboardEnabled: true}).Error; err != nil {
		t.Fatal(err)
	}
	cfg, err := traefik.NewProvider(tx, config.TraefikConfig{Enabled: true, BaseDomain: "example.net"}, false).
		Generate(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	const want = "Host(`dashboard.example.net`) && PathPrefix(`/traefik`)"
	r := cfg.HTTP.Routers["traefik-dashboard"]
	if r.Rule != want || r.Service != "api@internal" || !slices.Contains(r.Middlewares, "tidefly-auth") {
		t.Errorf("router = %+v", r)
	}
	for name, r := range cfg.HTTP.Routers {
		if strings.Contains(r.Rule, "traefik.example.net") {
			t.Errorf("%s: %s", name, r.Rule)
		}
	}
}

// Every replica on a worker gets a share, also while a new version comes up.
func TestWorkerRoutesLeadToEveryPort(t *testing.T) {
	db := open(t)
	worker := &models.WorkerNode{ID: uuid.NewString(), Name: uuid.NewString(), LastSeenIP: "2001:db8::7"}
	if err := db.Create(worker).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Unscoped().Delete(worker) })
	svc := exposed(t, db, "w"+uuid.NewString(), uuid.NewString()+".example.org")
	svc.WorkerID, svc.WorkerPorts = worker.ID, []int32{32001, 32002}
	svc.Status, svc.PublicURL = models.ServiceStatusDeploying, "https://w.example.org"
	if err := db.Save(svc).Error; err != nil {
		t.Fatal(err)
	}

	generate := func(token string) *traefik.TraefikConfig {
		p := traefik.NewProvider(db, config.TraefikConfig{ProviderToken: token}, false)
		p.ReachWorkers(link)
		cfg, err := p.Generate(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		return cfg
	}
	// The routes carry the key of Traefik: without a token there are none.
	for id := range generate("").HTTP.Services {
		if strings.Contains(id, svc.ID.String()) {
			t.Errorf("service %s without a provider token", id)
		}
	}

	cfg := generate("secret")
	var got []string
	for id, s := range cfg.HTTP.Services {
		if !strings.Contains(id, svc.ID.String()) || s.Weighted == nil {
			continue
		}
		for _, w := range s.Weighted.Services {
			replica := cfg.HTTP.Services[w.Name].LoadBalancer
			transport := cfg.HTTP.ServersTransports[replica.ServersTransport]
			if len(transport.Certificates) != 1 || len(transport.RootCAs) != 1 {
				t.Errorf("transport = %+v", transport)
			}
			got = append(got, replica.Servers[0].URL+" "+transport.ServerName)
		}
	}
	name := "." + worker.ID + ".worker.tidefly"
	want := []string{
		"https://[2001:db8::7]:7444 p32001" + name, "https://[2001:db8::7]:7444 p32002" + name,
	}
	if !slices.Equal(got, want) {
		t.Errorf("servers = %v", got)
	}
}

func link() (ca.Link, error) {
	return ca.Link{CertPEM: "cert", KeyPEM: "key", CAPEM: "ca"}, nil
}
