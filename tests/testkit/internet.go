package testkit

import (
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

// internet answers requests to hosts a test plays, and lets nothing else leave
// the machine.
type internet struct {
	local http.RoundTripper

	mu    sync.Mutex
	hosts map[string]http.Handler
}

var outside = &internet{local: http.DefaultTransport, hosts: map[string]http.Handler{}}

func init() { http.DefaultTransport = outside }

func (i *internet) RoundTrip(r *http.Request) (*http.Response, error) {
	host := r.URL.Hostname()
	if ip := net.ParseIP(host); host == "localhost" || ip != nil && ip.IsLoopback() {
		return i.local.RoundTrip(r)
	}
	i.mu.Lock()
	h := i.hosts[host]
	i.mu.Unlock()
	if h == nil {
		return nil, fmt.Errorf("testkit: nobody plays %s", host)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec.Result(), nil
}

// Play answers as the host until the test ends.
func Play(t *testing.T, host string, h http.HandlerFunc) {
	t.Helper()
	outside.mu.Lock()
	defer outside.mu.Unlock()
	outside.hosts[host] = h
	t.Cleanup(func() {
		outside.mu.Lock()
		defer outside.mu.Unlock()
		delete(outside.hosts, host)
	})
}
