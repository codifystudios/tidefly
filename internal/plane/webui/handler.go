// Package webui serves the dashboard that is built into the plane.
package webui

import (
	"bytes"
	"embed"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/go-chi/chi/v5/middleware"
)

// The image build and backend:build copy apps/web/build into files.
//
//go:embed all:files
var embedded embed.FS

// Terminals and toasts set styles at runtime.
const policy = "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; " +
	"font-src 'self' data:; object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'"

// backendPaths belong to the API, every other path to the dashboard.
var backendPaths = []string{"/api", "/webhooks", "/health", "/docs", "/schemas"}

// Files returns the dashboard of this build.
func Files() fs.FS {
	files, err := fs.Sub(embedded, "files")
	if err != nil {
		panic(err)
	}
	return files
}

// Split sends the backend's paths to api and the rest to ui.
func Split(api, ui http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if isBackend(r.URL.Path) {
			api.ServeHTTP(w, r)
			return
		}
		ui.ServeHTTP(w, r)
	})
}

func isBackend(p string) bool {
	// openapi.json, openapi.yaml and their variants.
	if strings.HasPrefix(p, "/openapi") {
		return true
	}
	for _, prefix := range backendPaths {
		if p == prefix || strings.HasPrefix(p, prefix+"/") {
			return true
		}
	}
	return false
}

// Handler serves the dashboard in files. The dashboard routes itself, so a path
// that is no file gets its index page.
func Handler(files fs.FS) http.Handler {
	return middleware.Compress(5)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		serve(w, r, files)
	}))
}

func serve(w http.ResponseWriter, r *http.Request, files fs.FS) {
	h := w.Header()
	h.Set("Content-Security-Policy", policy)
	h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), payment=()")
	h.Set("Referrer-Policy", "same-origin")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-Frame-Options", "DENY")
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		h.Set("Allow", "GET, HEAD")
		http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
		return
	}

	name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
	// Vite puts a hash of the content into every name below assets.
	hashed := strings.HasPrefix(name, "assets/")
	if info, err := fs.Stat(files, name); err == nil && !info.IsDir() && name != "index.html" {
		if hashed {
			h.Set("Cache-Control", "public, max-age=31536000, immutable")
		}
		http.ServeFileFS(w, r, files, name)
		return
	}
	if hashed {
		http.NotFound(w, r)
		return
	}

	index, err := fs.ReadFile(files, "index.html")
	if err != nil {
		http.Error(w, "this plane was built without the dashboard, run moon run web:dev", http.StatusNotFound)
		return
	}
	h.Set("Cache-Control", "no-cache")
	http.ServeContent(w, r, "index.html", time.Time{}, bytes.NewReader(index))
}
