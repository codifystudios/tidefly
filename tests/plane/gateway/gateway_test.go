package gateway_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/binary"
	"encoding/json"
	"encoding/pem"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/codifystudios/tidefly/internal/plane/gateway"
)

func certPEM(t *testing.T) (cert, key string, pool *x509.CertPool) {
	t.Helper()
	private, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "db.test"}, DNSNames: []string{"db.test"},
		NotAfter: time.Now().Add(time.Hour), IsCA: true, BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &private.PublicKey, private)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := x509.MarshalPKCS8PrivateKey(private)
	if err != nil {
		t.Fatal(err)
	}
	cert = string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
	key = string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: encoded}))
	pool = x509.NewCertPool()
	pool.AppendCertsFromPEM([]byte(cert))
	return cert, key, pool
}

func packet(seq byte, body []byte) []byte {
	return append([]byte{byte(len(body)), byte(len(body) >> 8), 0, seq}, body...)
}

// greeting of a server with the given capabilities.
func greeting(capabilities uint16) []byte {
	body := append([]byte{10}, "9.7.0\x00"...)
	body = append(body, make([]byte, 4+8+1)...)
	body = binary.LittleEndian.AppendUint16(body, capabilities)
	return packet(0, body)
}

// database greets, takes the request for TLS and then repeats what it hears.
func database(t *testing.T, capabilities uint16) (address, cert string, dialed *atomic.Int32) {
	t.Helper()
	cert, key, _ := certPEM(t)
	pair, err := tls.X509KeyPair([]byte(cert), []byte(key))
	if err != nil {
		t.Fatal(err)
	}
	l, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	dialed = &atomic.Int32{}
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			dialed.Add(1)
			go func() {
				defer func() { _ = conn.Close() }()
				_, _ = conn.Write(greeting(capabilities))
				if _, err := io.ReadFull(conn, make([]byte, 36)); err != nil {
					return
				}
				secure := tls.Server(conn, &tls.Config{Certificates: []tls.Certificate{pair}})
				_, _ = io.Copy(secure, secure)
			}()
		}
	}()
	return l.Addr().String(), cert, dialed
}

func serve(t *testing.T, g *gateway.Gateway) string {
	t.Helper()
	l, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	go func() { _ = g.Serve(context.Background(), l) }()
	return l.Addr().String()
}

// connect does what a client does: greeting, request for TLS, handshake.
func connect(t *testing.T, address string, pool *x509.CertPool) (*tls.Conn, error) {
	t.Helper()
	conn, err := (&net.Dialer{}).DialContext(t.Context(), "tcp", address)
	if err != nil {
		return nil, err
	}
	t.Cleanup(func() { _ = conn.Close() })
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	head := make([]byte, 4)
	if _, err := io.ReadFull(conn, head); err != nil {
		return nil, err
	}
	if _, err := io.ReadFull(conn, make([]byte, int(head[0]))); err != nil {
		return nil, err
	}
	request := make([]byte, 32)
	binary.LittleEndian.PutUint16(request, 0x800)
	if _, err := conn.Write(packet(1, request)); err != nil {
		return nil, err
	}
	secure := tls.Client(conn, &tls.Config{RootCAs: pool, ServerName: "db.test"})
	return secure, secure.HandshakeContext(t.Context())
}

func echo(conn *tls.Conn) error {
	if _, err := conn.Write([]byte("hello")); err != nil {
		return err
	}
	_, err := io.ReadFull(conn, make([]byte, 5))
	return err
}

func TestGateway(t *testing.T) {
	cert, key, pool := certPEM(t)
	backend, backendCert, dialed := database(t, 0x800)
	g := gateway.New()
	address := serve(t, g)

	// Without a config nobody gets in, and the database is left alone.
	if _, err := connect(t, address, pool); err == nil {
		t.Error("connected without a config")
	}
	config := &gateway.Config{Cert: cert, Key: key, Backend: backend, BackendCert: backendCert}
	if err := g.Apply(config); err != nil {
		t.Fatal(err)
	}
	open, err := connect(t, address, pool)
	if err != nil {
		t.Fatal(err)
	}
	if err := echo(open); err != nil {
		t.Fatal(err)
	}

	// A list that leaves the client out closes its connection as well.
	config.Allow = []string{"203.0.113.0/24"}
	if err := g.Apply(config); err != nil {
		t.Fatal(err)
	}
	if err := echo(open); err == nil {
		t.Error("the connection of a stranger stayed")
	}
	before := dialed.Load()
	if _, err := connect(t, address, pool); err == nil {
		t.Error("a stranger got in")
	}
	if dialed.Load() != before {
		t.Error("a stranger reached the database")
	}
	config.Allow = []string{"127.0.0.1/32"}
	if err := g.Apply(config); err != nil {
		t.Fatal(err)
	}
	if _, err := connect(t, address, pool); err != nil {
		t.Errorf("an allowed client: %v", err)
	}
	if err := g.Apply(nil); err != nil {
		t.Fatal(err)
	}
	if _, err := connect(t, address, pool); err == nil {
		t.Error("connected although closed")
	}
}

func TestNothingPassesWithoutTLS(t *testing.T) {
	cert, key, _ := certPEM(t)
	backend, backendCert, _ := database(t, 0x800)
	g := gateway.New()
	if err := g.Apply(&gateway.Config{Cert: cert, Key: key, Backend: backend, BackendCert: backendCert}); err != nil {
		t.Fatal(err)
	}
	address := serve(t, g)
	login := make([]byte, 32)
	for name, send := range map[string][]byte{
		"a login in the clear": packet(1, append(login, "root\x00"...)),
		"no TLS capability":    packet(1, login),
	} {
		conn, err := (&net.Dialer{}).DialContext(t.Context(), "tcp", address)
		if err != nil {
			t.Fatal(err)
		}
		_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
		if _, err := conn.Write(send); err != nil {
			t.Fatal(err)
		}
		// The greeting and then the end, nothing of the database after it.
		got, _ := io.ReadAll(conn)
		if len(got) != len(greeting(0x800)) {
			t.Errorf("%s: got %d bytes", name, len(got))
		}
		_ = conn.Close()
	}
}

func TestProbe(t *testing.T) {
	with, cert, _ := database(t, 0x800)
	without, _, _ := database(t, 0)
	other, _, _ := certPEM(t)
	for name, c := range map[string]struct{ address, cert, want string }{
		"its certificate":     {with, cert, gateway.StateOK},
		"another certificate": {with, other, gateway.StateUntrusted},
		"none known":          {with, "", gateway.StateUntrusted},
		"no TLS":              {without, cert, gateway.StateNoTLS},
		"nobody there":        {"127.0.0.1:1", cert, gateway.StateDown},
	} {
		var der []byte
		if block, _ := pem.Decode([]byte(c.cert)); block != nil {
			der = block.Bytes
		}
		if got := gateway.Probe(t.Context(), c.address, der); got != c.want {
			t.Errorf("%s: %s, want %s", name, got, c.want)
		}
	}
}

// Another container that answers for the database gets nothing of the client.
func TestOnlyTheKnownDatabase(t *testing.T) {
	cert, key, pool := certPEM(t)
	backend, _, _ := database(t, 0x800)
	other, _, _ := certPEM(t)
	g := gateway.New()
	address := serve(t, g)
	for name, known := range map[string]string{"another certificate": other, "no certificate": ""} {
		if err := g.Apply(&gateway.Config{Cert: cert, Key: key, Backend: backend, BackendCert: known}); err != nil {
			t.Fatal(err)
		}
		conn, err := connect(t, address, pool)
		if err == nil {
			err = echo(conn)
		}
		if err == nil {
			t.Errorf("%s: the login went through", name)
		}
	}
}

// The gateway takes its config from the plane and keeps it while that is down.
func TestFollow(t *testing.T) {
	cert, key, pool := certPEM(t)
	backend, backendCert, _ := database(t, 0x800)
	var status atomic.Int32
	status.Store(http.StatusOK)
	var reported atomic.Value
	plane := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get(gateway.TokenHeader) != "secret" || r.URL.Path != gateway.Path {
			t.Errorf("request = %s %v", r.URL, r.Header)
		}
		if s := r.URL.Query().Get("state"); s != "" {
			reported.Store(s)
		}
		w.WriteHeader(int(status.Load()))
		_ = json.NewEncoder(w).Encode(gateway.Config{Cert: cert, Key: key, Backend: backend, BackendCert: backendCert})
	}))
	defer plane.Close()
	g := gateway.New()
	go g.Follow(t.Context(), plane.URL, "secret", 10*time.Millisecond)
	address := serve(t, g)

	eventually := func(want bool, what string) {
		t.Helper()
		for range 200 {
			if _, err := connect(t, address, pool); (err == nil) == want {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatal(what)
	}
	eventually(true, "never opened")
	status.Store(http.StatusServiceUnavailable)
	time.Sleep(50 * time.Millisecond)
	eventually(true, "closed because the plane was down")
	if reported.Load() != gateway.StateOK {
		t.Errorf("reported %v", reported.Load())
	}
	status.Store(http.StatusNotFound)
	eventually(false, "stayed open although the plane closed it")
}
