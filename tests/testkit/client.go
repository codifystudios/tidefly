package testkit

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

const password = "Testkit-password-1!"

// Client calls the API of a plane as one user, or as nobody.
type Client struct {
	header  http.Header
	t       *testing.T
	handler http.Handler
	token   string
	calls   *atomic.Uint32
}

// Answer is what the API said.
type Answer struct {
	Status int
	Body   []byte
	t      *testing.T
}

func newClient(t *testing.T, h http.Handler) *Client {
	return &Client{t: t, handler: h, calls: &atomic.Uint32{}}
}

// Do calls path below /api/v1, unless it starts with /health or /api.
func (c *Client) Do(method, path string, body any) Answer {
	c.t.Helper()
	var data []byte
	if body != nil {
		var err error
		if data, err = json.Marshal(body); err != nil {
			c.t.Fatal(err)
		}
	}
	if path != "/health" && !bytes.HasPrefix([]byte(path), []byte("/api/")) {
		path = "/api/v1" + path
	}
	req := httptest.NewRequestWithContext(c.t.Context(), method, path, bytes.NewReader(data))
	// Every call from an address of its own, or the rate limits end the test.
	n := c.calls.Add(1)
	req.RemoteAddr = fmt.Sprintf("10.%d.%d.%d:4000", n>>16&255, n>>8&255, n&255)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	for key, values := range c.header {
		req.Header[key] = values
	}
	rec := httptest.NewRecorder()
	c.handler.ServeHTTP(rec, req)
	return Answer{Status: rec.Code, Body: rec.Body.Bytes(), t: c.t}
}

// Want fails the test unless the status is the given one.
func (a Answer) Want(status int) Answer {
	a.t.Helper()
	if a.Status != status {
		a.t.Fatalf("status = %d, want %d: %s", a.Status, status, a.Body)
	}
	return a
}

// Into decodes the body.
func (a Answer) Into(v any) Answer {
	a.t.Helper()
	if err := json.Unmarshal(a.Body, v); err != nil {
		a.t.Fatalf("decode %s: %v", a.Body, err)
	}
	return a
}

// Anonymous is a caller without a session.
func (c *Client) Anonymous() *Client {
	copy := *c
	copy.token = ""
	return &copy
}

// SignIn returns a client of the user with this email.
func (c *Client) SignIn(email, password string) *Client {
	c.t.Helper()
	var out struct {
		AccessToken string `json:"access_token"`
	}
	c.Anonymous().Do(http.MethodPost, "/auth/login", map[string]string{"email": email, "password": password}).
		Want(http.StatusOK).Into(&out)
	copy := *c
	copy.token = out.AccessToken
	return &copy
}

// Gateway returns what the gateway asks the plane for: the routes there are.
func (c *Client) Gateway() string {
	c.t.Helper()
	gateway := c.Anonymous()
	gateway.header = http.Header{"X-Tidefly-Token": {providerToken}}
	return string(gateway.Do(http.MethodGet, "/internal/traefik-config", nil).Want(http.StatusOK).Body)
}

// Member creates a user without admin rights and signs in as them.
func (c *Client) Member(email string) *Client {
	c.t.Helper()
	var out struct {
		TempPassword string `json:"temp_password"`
	}
	c.Do(http.MethodPost, "/admin/users", map[string]any{"name": "member", "email": email, "role": "member"}).
		Want(http.StatusOK).Into(&out)
	return c.SignIn(email, out.TempPassword)
}

func (c *Client) setup() {
	c.t.Helper()
	c.Do(http.MethodPost, "/setup/admin", map[string]string{
		"first_name": "Test", "last_name": "Admin", "email": "admin@example.com", "password": password,
	}).Want(http.StatusOK)
	c.token = c.SignIn("admin@example.com", password).token
}

// Token is the one the client is signed in with.
func (c *Client) Token() string { return c.token }
