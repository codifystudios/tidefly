package dbaccess_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"github.com/codifystudios/tidefly/internal/plane/dbaccess"
	"github.com/codifystudios/tidefly/internal/plane/gateway"
	"github.com/codifystudios/tidefly/internal/plane/infra/database"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/manifest"
	"github.com/codifystudios/tidefly/internal/plane/models"
)

// server is a runtime that only remembers containers.
type server struct {
	runtime.Runtime
	containers map[string]runtime.Container
	specs      map[string]runtime.ContainerSpec
	stuck      bool
	busy       string
	rootless   bool
	// dbCert is what the database shows, nil while it shows nothing.
	dbCert  []byte
	created int
}

func (s *server) Output(context.Context, string, []string) ([]byte, error) {
	if s.dbCert == nil {
		return nil, errors.New("sh exited with 1")
	}
	return append([]byte("CONNECTED\n"), s.dbCert...), nil
}

// ListContainers leaves out internal containers, as the runtimes do.
func (s *server) ListContainers(context.Context, bool) ([]runtime.Container, error) {
	var out []runtime.Container
	for _, c := range s.containers {
		if c.Labels[runtime.LabelInternal] != runtime.LabelTrue {
			out = append(out, c)
		}
	}
	return out, nil
}

func (s *server) ListAllContainers(context.Context) ([]runtime.Container, error) {
	var out []runtime.Container
	for _, c := range s.containers {
		out = append(out, c)
	}
	return out, nil
}

func (s *server) GetContainer(_ context.Context, id string) (*runtime.ContainerDetails, error) {
	return &runtime.ContainerDetails{Networks: []string{"tidefly_stack_shop", "tidefly_proxy", "tidefly_shop"}}, nil
}

func (s *server) CreateContainer(_ context.Context, spec runtime.ContainerSpec) error {
	if spec.Ports[0].HostPort == s.busy {
		return errors.New("Bind for 0.0.0.0 failed: port is already allocated")
	}
	s.created++
	s.specs[spec.Name] = spec
	s.containers[spec.Name] = runtime.Container{
		ID: spec.Name, Name: spec.Name, State: "running", Labels: spec.Labels,
	}
	return nil
}

func (s *server) DeleteContainer(_ context.Context, id string, _ bool) error {
	if s.stuck {
		return errors.New("busy")
	}
	delete(s.containers, id)
	return nil
}

func (s *server) SystemInfo(context.Context) (runtime.SystemInfo, error) {
	return runtime.SystemInfo{Rootless: s.rootless}, nil
}

type fixture struct {
	t       *testing.T
	db      *gorm.DB
	rt      *server
	m       *dbaccess.Manager
	acme    string
	domains []string
}

func setup(t *testing.T) *fixture {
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
	// A transaction, so that no service of another test is listed.
	tx := db.Begin()
	t.Cleanup(func() { tx.Rollback() })
	tx.Unscoped().Where("1 = 1").Delete(&models.Service{})
	tx.Exec("DELETE FROM database_ports")

	dbCert, _ := pair(t)
	f := &fixture{
		t: t, db: tx, acme: filepath.Join(t.TempDir(), "acme.json"),
		rt: &server{dbCert: dbCert, containers: map[string]runtime.Container{}, specs: map[string]runtime.ContainerSpec{}},
	}
	f.m = dbaccess.New(tx, f.rt, dbaccess.Options{
		ACMEFile: f.acme, Plane: "http://plane:8181", Build: "1",
		Image: func(context.Context) (string, error) { return "plane:1", nil },
	})
	return f
}

// add creates an opened database with a running container.
func (f *fixture) add(name, more string) *models.Service {
	f.t.Helper()
	domain := name + "-" + uuid.NewString()[:8] + ".example.org"
	svc := &models.Service{
		ID: uuid.New(), Name: name, ManifestService: true, Status: models.ServiceStatusRunning,
		ManifestJSON: `{"spec":{"expose":{"domain":"` + domain + `","port":3306,"protocol":"mysql"` + more + `}}}`,
	}
	if err := f.db.Create(svc).Error; err != nil {
		f.t.Fatal(err)
	}
	f.rt.containers[name] = runtime.Container{
		ID: name, Name: name, State: "running",
		Labels: map[string]string{"tidefly.service-id": svc.ID.String()},
	}
	f.domains = append(f.domains, domain)
	return svc
}

// certify writes what Traefik stores once it has the certificates.
func (f *fixture) certify() {
	f.t.Helper()
	cert, key := pair(f.t)
	var certs []map[string]any
	for _, d := range f.domains {
		certs = append(certs, map[string]any{
			"domain":      map[string]string{"main": d},
			"certificate": base64.StdEncoding.EncodeToString(cert),
			"key":         base64.StdEncoding.EncodeToString(key),
		})
	}
	data, err := json.Marshal(map[string]any{"letsencrypt": map[string]any{"Certificates": certs}})
	if err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(f.acme, data, 0o600); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) reconcile() {
	f.t.Helper()
	if err := f.m.Reconcile(context.Background()); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) gateway(svc *models.Service) (runtime.ContainerSpec, bool) {
	name := "tidefly_gateway_" + svc.ID.String()
	_, ok := f.rt.containers[name]
	return f.rt.specs[name], ok
}

func (f *fixture) set(svc *models.Service, column string, value any) {
	f.t.Helper()
	if err := f.db.Model(svc).Update(column, value).Error; err != nil {
		f.t.Fatal(err)
	}
}

func port(spec runtime.ContainerSpec) string { return spec.Ports[0].HostPort }

func TestOpenAndClose(t *testing.T) {
	f := setup(t)
	svc := f.add("db", "")

	f.reconcile()
	if _, ok := f.gateway(svc); ok {
		t.Fatal("listening without a certificate")
	}
	if a := f.m.Access(svc.ID.String()); a.State != manifest.AccessWaiting || !strings.HasSuffix(a.Address, ":13300") {
		t.Errorf("access = %+v", a)
	}

	f.certify()
	f.reconcile()
	spec, ok := f.gateway(svc)
	if !ok {
		t.Fatal("no gateway")
	}
	// One that runs is left alone.
	created := f.rt.created
	f.reconcile()
	if f.rt.created != created {
		t.Fatal("a running gateway was replaced")
	}
	if port(spec) != "13300" || spec.Ports[0].ContainerPort != 3307 || spec.Network != "tidefly_shop" || !spec.Ports[0].IPv6 ||
		spec.Expose == nil || spec.Expose.Network != "tidefly_proxy" || !slices.Equal(spec.Args, []string{gateway.Flag}) ||
		len(spec.Volumes) != 0 || spec.Labels["tidefly.service-id"] != "" {
		t.Errorf("spec = %+v", spec)
	}
	var stored models.Service
	f.db.First(&stored, "id = ?", svc.ID)
	if stored.PublicURL != f.domains[0]+":13300" {
		t.Errorf("url = %q", stored.PublicURL)
	}

	// Stopping closes, and starting again keeps the port.
	f.set(svc, "status", models.ServiceStatusStopped)
	f.reconcile()
	if _, ok := f.gateway(svc); ok {
		t.Fatal("open although stopped")
	}
	other := f.add("other", "")
	f.certify()
	f.reconcile()
	if spec, _ := f.gateway(other); port(spec) != "13301" {
		t.Errorf("another database got port %s", port(spec))
	}
	f.set(svc, "status", models.ServiceStatusRunning)
	f.reconcile()
	if spec, _ := f.gateway(svc); port(spec) != "13300" {
		t.Errorf("port = %s", port(spec))
	}

	// A removal that fails is shown and tried again.
	f.rt.stuck = true
	f.set(svc, "manifest_json", `{"spec":{}}`)
	if err := f.m.Reconcile(context.Background()); err == nil {
		t.Error("no error")
	}
	if a := f.m.Access(svc.ID.String()); a.State != manifest.AccessClosing {
		t.Errorf("state = %s", a.State)
	}
	f.rt.stuck = false
	f.reconcile()
	if _, ok := f.gateway(svc); ok || f.m.Access(svc.ID.String()).State != manifest.AccessClosed {
		t.Error("still open")
	}

	// A deleted service frees its port.
	f.db.Delete(svc)
	f.reconcile()
	var rows int64
	f.db.Table("database_ports").Count(&rows)
	if rows != 1 {
		t.Errorf("%d ports kept", rows)
	}
}

func TestForeignPortIsLeftAlone(t *testing.T) {
	f := setup(t)
	svc := f.add("db", "")
	f.certify()
	f.rt.busy = strconv.Itoa(dbaccess.FirstPort)
	if err := f.m.Reconcile(context.Background()); err == nil {
		t.Fatal("no error")
	}
	f.reconcile()
	if spec, ok := f.gateway(svc); !ok || port(spec) != "13301" {
		t.Errorf("spec = %+v", spec)
	}
}

func TestWhatStaysClosed(t *testing.T) {
	f := setup(t)
	f.rt.rootless = true
	listed := f.add("listed", `,"allow":["203.0.113.7/32"]`)
	worker := f.add("worker", "")
	f.set(worker, "worker_id", uuid.NewString())
	f.certify()
	f.reconcile()
	for _, svc := range []*models.Service{listed, worker} {
		if _, ok := f.gateway(svc); ok {
			t.Errorf("%s is open", svc.Name)
		}
	}
	if f.m.Refusal(worker) == "" {
		t.Error("a database on a worker is accepted")
	}
}

func TestHandlerGivesOnlyItsOwn(t *testing.T) {
	f := setup(t)
	svc := f.add("db", `,"allow":["203.0.113.7/32"]`)
	f.certify()
	f.reconcile()
	spec, _ := f.gateway(svc)
	var token string
	for _, e := range spec.Env {
		if v, ok := strings.CutPrefix(e, gateway.EnvToken+"="); ok {
			token = v
		}
	}
	ask := func(token string) *httptest.ResponseRecorder {
		req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, gateway.Path+"?state=ok", http.NoBody)
		req.Header.Set(gateway.TokenHeader, token)
		rec := httptest.NewRecorder()
		f.m.Handler()(rec, req)
		return rec
	}
	for _, bad := range []string{"", "nonsense"} {
		if rec := ask(bad); rec.Code != http.StatusNotFound {
			t.Errorf("token %q: %d", bad, rec.Code)
		}
	}
	rec := ask(token)
	var c gateway.Config
	if err := json.NewDecoder(rec.Body).Decode(&c); err != nil {
		t.Fatalf("%d: %v", rec.Code, err)
	}
	if c.Backend != "db:3306" || c.Cert == "" || c.Key == "" || !slices.Equal(c.Allow, []string{"203.0.113.7/32"}) {
		t.Errorf("config = %+v", c.Backend)
	}
	f.reconcile()
	if a := f.m.Access(svc.ID.String()); a.State != manifest.AccessOpen {
		t.Errorf("state = %s", a.State)
	}
	f.set(svc, "manifest_json", `{"spec":{}}`)
	if rec := ask(token); rec.Code != http.StatusNotFound {
		t.Errorf("closed: %d", rec.Code)
	}
}

func TestOnlyTheCertificateReadInTheContainer(t *testing.T) {
	f := setup(t)
	svc := f.add("db", "")
	f.certify()
	first := f.rt.dbCert
	f.rt.dbCert = nil
	f.reconcile()
	if _, ok := f.gateway(svc); ok || f.m.Access(svc.ID.String()).State != manifest.AccessUnverified {
		t.Fatal("open without the certificate of the database")
	}
	f.rt.dbCert = first
	f.reconcile()
	spec, ok := f.gateway(svc)
	if !ok {
		t.Fatal("no gateway")
	}
	ask := func(state string) gateway.Config {
		t.Helper()
		req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, gateway.Path+"?state="+state, http.NoBody)
		for _, e := range spec.Env {
			if v, ok := strings.CutPrefix(e, gateway.EnvToken+"="); ok {
				req.Header.Set(gateway.TokenHeader, v)
			}
		}
		rec := httptest.NewRecorder()
		f.m.Handler()(rec, req)
		var c gateway.Config
		if err := json.NewDecoder(rec.Body).Decode(&c); err != nil {
			t.Fatalf("%d: %v", rec.Code, err)
		}
		return c
	}
	if c := ask(gateway.StateOK); c.BackendCert != string(first) {
		t.Fatalf("certificate = %q", c.BackendCert)
	}
	// A new certificate is read once the gateway saw it, not before.
	f.rt.dbCert, _ = pair(t)
	f.reconcile()
	if c := ask(gateway.StateUntrusted); c.BackendCert != string(first) {
		t.Error("read again unasked")
	}
	f.reconcile()
	if c := ask(gateway.StateOK); c.BackendCert != string(f.rt.dbCert) {
		t.Error("not read again")
	}
}
