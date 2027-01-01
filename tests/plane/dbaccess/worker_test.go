package dbaccess_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/codifystudios/tidefly/internal/plane/dbaccess"
	"github.com/codifystudios/tidefly/internal/plane/gateway"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime/remote"
	"github.com/codifystudios/tidefly/internal/plane/manifest"
	"github.com/codifystudios/tidefly/internal/plane/models"
	"github.com/codifystudios/tidefly/internal/plane/platform/ca"
	"github.com/codifystudios/tidefly/internal/workerlink"
)

// away is a worker that does not answer, or whose agent knows no commands.
type away struct {
	*server
	offline, old bool
}

func (a away) ListAllContainers(ctx context.Context) ([]runtime.Container, error) {
	if a.offline {
		return nil, errors.New("offline")
	}
	return a.server.ListAllContainers(ctx)
}

func (a away) Output(ctx context.Context, id string, cmd []string) ([]byte, error) {
	if a.old {
		return nil, remote.ErrUnsupported
	}
	return a.server.Output(ctx, id, cmd)
}

func TestDatabaseOnAWorker(t *testing.T) {
	f := setup(t)
	node := &models.WorkerNode{ID: uuid.NewString(), Name: "w-" + uuid.NewString()[:8], LastSeenIP: "192.0.2.7"}
	if err := f.db.Create(node).Error; err != nil {
		t.Fatal(err)
	}
	dbCert, _ := pair(t)
	worker := &away{server: &server{dbCert: dbCert, containers: map[string]runtime.Container{}}}
	f.m = dbaccess.New(f.db, f.rt, dbaccess.Options{
		ACMEFile: f.acme, Plane: "http://plane:8181", Build: "1",
		Image:  func(context.Context) (string, error) { return "plane:1", nil },
		Worker: func(context.Context, string) (runtime.Runtime, error) { return *worker, nil },
		Link: func(id, name string) func() (ca.Link, error) {
			return func() (ca.Link, error) { return ca.Link{CertPEM: name, KeyPEM: "key", CAPEM: "ca"}, nil }
		},
	})

	svc := f.add("db", "")
	// Its container is on the worker, not on the plane.
	delete(f.rt.containers, "db")
	on := func(port int) {
		t.Helper()
		worker.containers = map[string]runtime.Container{"db": {
			ID: "db", Name: "db", State: "running", Labels: map[string]string{
				runtime.LabelServiceID: svc.ID.String(), workerlink.LabelHostPort: strconv.Itoa(port),
			},
		}}
		svc.WorkerID, svc.WorkerPorts = node.ID, []int32{int32(port)}
		if err := f.db.Model(svc).Select("WorkerID", "WorkerPorts").Updates(svc).Error; err != nil {
			t.Fatal(err)
		}
	}
	on(20001)
	f.certify()

	worker.old = true
	f.reconcile()
	if _, ok := f.gateway(svc); ok || f.m.Access(svc.ID.String()).State != manifest.AccessOutdated {
		t.Fatalf("state = %s", f.m.Access(svc.ID.String()).State)
	}
	worker.old = false
	f.reconcile()
	spec, ok := f.gateway(svc)
	if !ok || spec.Network != manifest.ProxyNetwork || spec.Expose != nil {
		t.Fatalf("spec = %+v", spec)
	}

	ask := func() (gateway.Config, int) {
		t.Helper()
		req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, gateway.Path, http.NoBody)
		for _, e := range spec.Env {
			if v, ok := strings.CutPrefix(e, gateway.EnvToken+"="); ok {
				req.Header.Set(gateway.TokenHeader, v)
			}
		}
		rec := httptest.NewRecorder()
		f.m.Handler()(rec, req)
		var c gateway.Config
		_ = json.NewDecoder(rec.Body).Decode(&c)
		return c, rec.Code
	}
	c, _ := ask()
	if c.Backend != "192.0.2.7:7444" || c.Worker == nil || c.Worker.Cert != workerlink.GatewayName(svc.ID.String()) ||
		c.Worker.ServerName != workerlink.ServerName(node.ID, 20001) || c.BackendCert != string(dbCert) {
		t.Fatalf("config = %+v", c.Worker)
	}
	// A redeploy moves the port, the gateway follows without being replaced.
	created := f.rt.created
	on(20002)
	f.reconcile()
	if c, _ := ask(); c.Worker.ServerName != workerlink.ServerName(node.ID, 20002) || f.rt.created != created {
		t.Errorf("server name = %s", c.Worker.ServerName)
	}

	worker.offline = true
	f.reconcile()
	if _, ok := f.gateway(svc); !ok {
		t.Error("the gateway of a worker that is away was removed")
	}
	if err := f.db.Model(node).Update("status", models.WorkerStatusRevoked).Error; err != nil {
		t.Fatal(err)
	}
	f.reconcile()
	if _, ok := f.gateway(svc); ok || second(ask()) != http.StatusNotFound {
		t.Error("open on a revoked worker")
	}
}

func second(_ gateway.Config, code int) int { return code }
