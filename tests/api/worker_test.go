package api_test

import (
	"crypto"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"math/big"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/codifystudios/tidefly/tests/testkit"
)

// projectOn creates a project whose services run on a worker.
func projectOn(t *testing.T, c *testkit.Client, name, workerID string) (id string) {
	t.Helper()
	var out struct {
		ID string `json:"id"`
	}
	c.Do(http.MethodPost, "/projects", map[string]any{"name": name, "worker_id": workerID}).
		Want(http.StatusOK).Into(&out)
	return out.ID
}

func TestServiceOnAWorker(t *testing.T) {
	p := testkit.Start(t)
	w := p.Worker("edge")
	web := deploy(t, p, projectOn(t, p.Client, "shop", w.ID()), "web")

	if w.Runtime.State("web") != "running" || len(p.Runtime.Names()) != 0 {
		t.Fatalf("on the worker %v, on the plane %v", w.Runtime.Names(), p.Runtime.Names())
	}
	containers := "/agent/workers/" + w.ID() + "/containers"
	if body := p.Client.Do(http.MethodGet, containers, nil).Want(http.StatusOK).Body; !strings.Contains(string(body), `"web"`) {
		t.Errorf("containers of the worker: %s", body)
	}
	logs := p.Client.Do(http.MethodGet, containers+"/web/logs?follow=false", nil).Want(http.StatusOK).Body
	if !strings.Contains(string(logs), "ready to accept connections") || !strings.Contains(string(logs), "event: done") {
		t.Errorf("logs: %s", logs)
	}

	p.Client.Do(http.MethodPatch, "/manifest/"+web.ID, map[string]any{"image": "nginx:1.30"}).Want(http.StatusOK)
	p.Eventually("the new image", func() bool {
		return runs(w.Runtime, "nginx:1.30") && get(p.Client, web.ID).Status == "running"
	})
	p.Client.Do(http.MethodPut, "/manifest/"+web.ID+"/expose",
		map[string]any{"enabled": true, "domain": "web.apps.test", "port": 80}).Want(http.StatusOK)
	p.Eventually("the route to the worker", func() bool {
		return strings.Contains(p.Client.Gateway(), "Host(`web.apps.test`)") && get(p.Client, web.ID).Status == "running"
	})
	name := w.Runtime.Names()[0]

	// What dies on the worker is brought back there.
	w.Runtime.Crash(name)
	p.Reconcile("the service to be back", func() bool { return runs(w.Runtime, "nginx:1.30") })

	// A worker that is away keeps its services as they are.
	w.Stop()
	p.Client.Do(http.MethodGet, containers, nil).Want(http.StatusNotFound)
	if got := get(p.Client, web.ID).Status; got != "running" {
		t.Errorf("status while the worker is away: %s", got)
	}
	w.Start()
	p.Client.Do(http.MethodDelete, "/manifest/"+web.ID, nil).Want(http.StatusNoContent)
	p.Eventually("the containers to go", func() bool { return len(w.Runtime.Names()) == 0 })
}

// runs says whether a container of the image is running.
func runs(rt *testkit.Runtime, image string) bool {
	for _, name := range rt.Names() {
		if spec, _ := rt.Spec(name); spec.Image == image && rt.State(name) == "running" {
			return true
		}
	}
	return false
}

// An agent renews a certificate that ends soon by itself.
func TestWorkerRenewsItsCertificate(t *testing.T) {
	p := testkit.Start(t)
	w := p.Worker("edge")
	w.Stop()
	expireSoon(t, w.Config.Plane.CertFile, w.Config.Plane.KeyFile)

	w.Start()
	p.Eventually("a new certificate", func() bool {
		return time.Until(certificate(t, w.Config.Plane.CertFile).NotAfter) > 60*24*time.Hour
	})
}

// expireSoon replaces the certificate by one of the same key that ends tomorrow.
func expireSoon(t *testing.T, certFile, keyFile string) {
	t.Helper()
	pair, err := tls.LoadX509KeyPair(certFile, keyFile)
	if err != nil {
		t.Fatal(err)
	}
	key, ok := pair.PrivateKey.(crypto.Signer)
	if !ok {
		t.Fatal("the key cannot sign")
	}
	old := certificate(t, certFile)
	soon := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: old.Subject,
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(24 * time.Hour),
	}
	der, err := x509.CreateCertificate(rand.Reader, soon, soon, key.Public(), key)
	if err != nil {
		t.Fatal(err)
	}
	data := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	if err := os.WriteFile(certFile, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func certificate(t *testing.T, file string) *x509.Certificate {
	t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	block, _ := pem.Decode(data)
	if block == nil {
		t.Fatalf("no certificate in %s", file)
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	return cert
}

// A server that was removed for good comes back as a new one, and knows it.
func TestRemovedWorkerRegistersAnew(t *testing.T) {
	p := testkit.Start(t)
	w := p.Worker("edge")
	first := w.ID()
	worker := "/agent/workers/" + first

	p.Client.Do(http.MethodDelete, worker+"/permanent", nil).Want(http.StatusNotFound)
	p.Client.Do(http.MethodDelete, worker, nil).Want(http.StatusNoContent)
	if got := p.WorkerStatus(first); got != "revoked" {
		t.Fatalf("status = %q", got)
	}
	p.Client.Do(http.MethodDelete, worker+"/permanent", nil).Want(http.StatusNoContent)
	w.Stop()

	w.Config.Agent.ID = first
	w.Config.Plane.Token = p.Token()
	w.Start()
	if w.ID() == first {
		t.Fatal("the server kept the ID it was removed with")
	}
}
