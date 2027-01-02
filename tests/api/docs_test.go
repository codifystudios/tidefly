package api_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/codifystudios/tidefly/tests/testkit"
)

func TestAPIReferenceNeedsASignIn(t *testing.T) {
	p := testkit.Start(t)
	get := func(path string, header ...string) *httptest.ResponseRecorder {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
		for i := 0; i+1 < len(header); i += 2 {
			req.Header.Set(header[i], header[i+1])
		}
		rec := httptest.NewRecorder()
		p.Handler.ServeHTTP(rec, req)
		return rec
	}
	for _, path := range []string{"/docs", "/openapi.json", "/openapi.yaml", "/schemas/ErrorModel.json"} {
		if rec := get(path); rec.Code != http.StatusUnauthorized || strings.Contains(rec.Body.String(), "openapi") {
			t.Errorf("%s without a session = %d", path, rec.Code)
		}
		if rec := get(path, "Authorization", "Bearer nonsense"); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s with a bad token = %d", path, rec.Code)
		}
		if rec := get(path, "Authorization", "Bearer "+p.Client.Token()); rec.Code != http.StatusOK {
			t.Errorf("%s signed in = %d", path, rec.Code)
		}
	}
	rec := get("/docs", "Accept", "text/html")
	if rec.Code != http.StatusFound || rec.Header().Get("Location") != "/login?redirect=%2Fdocs" {
		t.Errorf("a browser = %d %q", rec.Code, rec.Header().Get("Location"))
	}
}
