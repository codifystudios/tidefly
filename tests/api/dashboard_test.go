package api_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/codifystudios/tidefly/tests/testkit"
)

func TestDashboardBesideTheAPI(t *testing.T) {
	p := testkit.Start(t)
	get := func(path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		p.Handler.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil))
		return rec
	}
	// With or without a build, a page gets the dashboard's own policy.
	page := get("/dashboard/containers")
	if got := page.Header().Get("Content-Security-Policy"); !strings.HasPrefix(got, "default-src 'self';") {
		t.Errorf("page policy = %q", got)
	}
	missing := get("/api/v1/nothing")
	if got := missing.Header().Get("Content-Security-Policy"); missing.Code != http.StatusNotFound || got != "default-src 'none'" {
		t.Errorf("unknown API path = %d %q", missing.Code, got)
	}
}
