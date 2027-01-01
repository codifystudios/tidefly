package workerlink_test

import (
	"context"
	"crypto/mldsa"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"io"
	"math/big"
	"net"
	"testing"
	"time"

	"github.com/codifystudios/tidefly/internal/workerlink"
)

var listen net.ListenConfig

type authority struct {
	cert *x509.Certificate
	key  *mldsa.PrivateKey
	pool *x509.CertPool
}

func (a *authority) issue(t *testing.T, name string, dns ...string) tls.Certificate {
	t.Helper()
	key, err := mldsa.GenerateKey(mldsa.MLDSA65())
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()), Subject: pkix.Name{CommonName: name}, DNSNames: dns,
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		KeyUsage:    x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth, x509.ExtKeyUsageServerAuth},
	}
	parent, signer := a.cert, a.key
	if parent == nil {
		template.IsCA, template.BasicConstraintsValid = true, true
		template.KeyUsage, template.ExtKeyUsage = x509.KeyUsageCertSign, nil
		parent, signer = template, key
	}
	der, err := x509.CreateCertificate(rand.Reader, template, parent, key.Public(), signer)
	if err != nil {
		t.Fatal(err)
	}
	if a.cert == nil {
		if a.cert, err = x509.ParseCertificate(der); err != nil {
			t.Fatal(err)
		}
		a.key, a.pool = key, x509.NewCertPool()
		a.pool.AddCert(a.cert)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
}

// echo is a container: it speaks plain text on the loopback address.
func echo(t *testing.T) int {
	t.Helper()
	l, err := listen.Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				defer func() { _ = c.Close() }()
				_, _ = io.Copy(c, c)
			}()
		}
	}()
	return l.Addr().(*net.TCPAddr).Port
}

// ask sends a line through the link and returns what comes back.
func ask(address string, config *tls.Config) string {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, err := (&tls.Dialer{Config: config}).DialContext(ctx, "tcp", address)
	if err != nil {
		return ""
	}
	defer func() { _ = conn.Close() }()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := conn.Write([]byte("hello")); err != nil {
		return ""
	}
	answer := make([]byte, 5)
	_, _ = io.ReadFull(conn, answer)
	return string(answer)
}

type flaky struct {
	net.Listener
	failed bool
}

func (f *flaky) Accept() (net.Conn, error) {
	if !f.failed {
		f.failed = true
		return nil, errors.New("too many open files")
	}
	return f.Listener.Accept()
}

func TestOnlyTraefikGetsThrough(t *testing.T) {
	ca := &authority{}
	ca.issue(t, "ca")
	worker := ca.issue(t, "tidefly-plane-worker-a", workerlink.CertName("a"))
	traefik := ca.issue(t, workerlink.ClientName)
	foreign := &authority{}
	foreign.issue(t, "ca")

	port := echo(t)
	server := &workerlink.Server{
		Certificate: func() (tls.Certificate, error) { return worker, nil },
		Authority:   func() (*x509.CertPool, error) { return ca.pool, nil },
		// The container on the port belongs to the service "db".
		Allowed: func(_ context.Context, p int, service string) bool {
			return p == port && (service == "" || service == "db")
		},
	}
	l, err := listen.Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error)
	// One failed accept must not end the link.
	go func() { done <- server.Serve(ctx, &flaky{Listener: l}) }()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	})

	client := func(serverName string, certs ...tls.Certificate) *tls.Config {
		return &tls.Config{ServerName: serverName, RootCAs: ca.pool, Certificates: certs, MinVersion: tls.VersionTLS13}
	}
	name := workerlink.ServerName("a", port)
	if got := ask(l.Addr().String(), client(name, traefik)); got != "hello" {
		t.Fatalf("traefik got %q", got)
	}
	if got := ask(l.Addr().String(), client(name, ca.issue(t, workerlink.GatewayName("db")))); got != "hello" {
		t.Errorf("the gateway of the database got %q", got)
	}
	for why, config := range map[string]*tls.Config{
		"the gateway of another":    client(name, ca.issue(t, workerlink.GatewayName("other"))),
		"a gateway of no service":   client(name, ca.issue(t, workerlink.GatewayName(""))),
		"a foreign gateway":         client(name, foreign.issue(t, workerlink.GatewayName("db"))),
		"no certificate":            client(name),
		"the certificate of worker": client(name, ca.issue(t, "tidefly-plane-worker-b")),
		"a foreign authority":       client(name, foreign.issue(t, workerlink.ClientName)),
		"another worker asked for":  client(workerlink.ServerName("b", port), traefik),
		"a port of no container":    client(workerlink.ServerName("a", port+1), traefik),
	} {
		if got := ask(l.Addr().String(), config); got == "hello" {
			t.Errorf("%s gets through", why)
		}
	}

	var dialer net.Dialer
	plain, err := dialer.DialContext(ctx, "tcp", l.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = plain.Close() }()
	_ = plain.SetDeadline(time.Now().Add(5 * time.Second))
	_, _ = plain.Write([]byte("hello, without TLS\r\n\r\n"))
	if got, _ := io.ReadAll(plain); string(got) == "hello, without TLS\r\n\r\n" {
		t.Error("plain text gets through")
	}
}
