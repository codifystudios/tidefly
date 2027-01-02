package traefik_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/codifystudios/tidefly/internal/plane/auth"
	"github.com/codifystudios/tidefly/internal/plane/infra/traefik"
)

func TestForwardAuthSendsBrowsersToTheLogin(t *testing.T) {
	handler := traefik.ForwardAuthHandler(auth.NewJWTService("0123456789012345678901234567890123"), nil,
		func(context.Context, string) bool { return false }, "https://plane.test/login")
	const login = "https://plane.test/login"
	for name, c := range map[string]struct {
		headers  map[string]string
		status   int
		location string
	}{
		"a browser": {headers: map[string]string{"Accept": "text/html"}, status: http.StatusFound, location: login},
		"behind Traefik": {
			headers:  map[string]string{"Accept": "text/html", "X-Forwarded-Host": "traefik.test"},
			status:   http.StatusFound,
			location: login + "?redirect=https%3A%2F%2Ftraefik.test%2F",
		},
		"a page that loads data": {
			headers: map[string]string{"Accept": "text/html", "X-Requested-With": "fetch"},
			status:  http.StatusUnauthorized,
		},
		"a bad token": {headers: map[string]string{"Authorization": "Bearer nothing"}, status: http.StatusUnauthorized},
	} {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
		for k, v := range c.headers {
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		handler(rec, req)
		if rec.Code != c.status || rec.Header().Get("Location") != c.location {
			t.Errorf("%s: %d %q", name, rec.Code, rec.Header().Get("Location"))
		}
	}
}
