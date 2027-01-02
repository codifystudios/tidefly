package webui_test

import (
	"compress/gzip"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/codifystudios/tidefly/internal/plane/webui"
)

var built = fstest.MapFS{
	"index.html":         {Data: []byte("<title>Tidefly</title>")},
	"favicon.svg":        {Data: []byte("<svg/>")},
	"assets/app-1a.js":   {Data: []byte("console.log(1)")},
	"assets/_lazy-2b.js": {Data: []byte("console.log(2)")},
}

func get(h http.Handler, method, path string, header ...string) *httptest.ResponseRecorder {
	req := httptest.NewRequestWithContext(context.Background(), method, path, nil)
	for i := 0; i+1 < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestPagesAndAssets(t *testing.T) {
	h := webui.Handler(built)
	const immutable = "public, max-age=31536000, immutable"
	for _, c := range []struct {
		path, body, cache string
		status            int
	}{
		{"/", "<title>Tidefly</title>", "no-cache", 200},
		{"/dashboard/containers/abc", "<title>Tidefly</title>", "no-cache", 200},
		{"/index.html", "<title>Tidefly</title>", "no-cache", 200},
		{"/assets", "<title>Tidefly</title>", "no-cache", 200},
		{"/favicon.svg", "<svg/>", "", 200},
		{"/assets/app-1a.js", "console.log(1)", immutable, 200},
		{"/assets/_lazy-2b.js", "console.log(2)", immutable, 200},
		{"/assets/gone-3c.js", "404 page not found\n", "", 404},
	} {
		rec := get(h, http.MethodGet, c.path)
		if rec.Code != c.status || rec.Body.String() != c.body || rec.Header().Get("Cache-Control") != c.cache {
			t.Errorf("%s = %d %q %q", c.path, rec.Code, rec.Header().Get("Cache-Control"), rec.Body)
		}
		if got := rec.Header().Get("Content-Security-Policy"); !strings.HasPrefix(got, "default-src 'self';") {
			t.Errorf("%s: policy %q", c.path, got)
		}
		if rec.Header().Get("X-Frame-Options") != "DENY" {
			t.Errorf("%s may be framed", c.path)
		}
	}
	if rec := get(h, http.MethodPost, "/dashboard"); rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST = %d", rec.Code)
	}
}

func TestAssetsAreCompressed(t *testing.T) {
	rec := get(webui.Handler(built), http.MethodGet, "/assets/app-1a.js", "Accept-Encoding", "gzip")
	if got := rec.Header().Get("Content-Encoding"); got != "gzip" {
		t.Fatalf("encoding = %q", got)
	}
	zr, err := gzip.NewReader(rec.Body)
	if err != nil {
		t.Fatal(err)
	}
	if body, err := io.ReadAll(zr); err != nil || string(body) != "console.log(1)" {
		t.Errorf("body = %q, %v", body, err)
	}
}

func TestWithoutABuild(t *testing.T) {
	rec := get(webui.Handler(fstest.MapFS{}), http.MethodGet, "/")
	if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "web:dev") {
		t.Errorf("%d %q", rec.Code, rec.Body)
	}
}

func TestSplit(t *testing.T) {
	name := func(s string) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, s) })
	}
	h := webui.Split(name("api"), name("ui"))
	for path, want := range map[string]string{
		"/api":                "api",
		"/api/v1/nothing":     "api",
		"/webhooks/42":        "api",
		"/health":             "api",
		"/docs":               "api",
		"/openapi.json":       "api",
		"/schemas/Error.json": "api",
		"/":                   "ui",
		"/login":              "ui",
		"/dashboard/webhooks": "ui",
		"/healthy":            "ui",
		"/assets/app-1a.js":   "ui",
	} {
		if got := get(h, http.MethodGet, path).Body.String(); got != want {
			t.Errorf("%s went to %s", path, got)
		}
	}
}
