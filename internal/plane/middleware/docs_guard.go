package middleware

import (
	"net/http"
	"net/url"
	"strings"

	"gorm.io/gorm"

	"github.com/codifystudios/tidefly/internal/plane/models"
)

var docsPaths = []string{"/docs", "/openapi", "/schemas"}

// GuardDocs keeps the API reference to signed-in users and hides it when
// api_docs_enabled is false. Checked on every request, no restart needed.
func GuardDocs(db *gorm.DB, signedIn func(*http.Request) bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !isDocs(r.URL.Path) {
				next.ServeHTTP(w, r)
				return
			}
			var s models.SystemSettings
			if err := db.First(&s).Error; err == nil && !s.APIDocsEnabled {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			if !signedIn(r) {
				// Someone in a browser signs in and comes back.
				if strings.Contains(r.Header.Get("Accept"), "text/html") {
					http.Redirect(w, r, "/login?redirect="+url.QueryEscape(r.URL.RequestURI()), http.StatusFound)
					return
				}
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func isDocs(path string) bool {
	for _, prefix := range docsPaths {
		if strings.HasPrefix(path, prefix) {
			return true
		}
	}
	return false
}
