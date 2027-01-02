package traefik

import (
	"context"
	"net/http"
	"net/url"
	"strings"

	"github.com/codifystudios/tidefly/internal/plane/auth"
	"github.com/codifystudios/tidefly/internal/plane/models"
)

// ForwardAuthHandler guards what only administrators may see, the Traefik
// dashboard: it shows every route and the settings of the middlewares.
//
//   - 200 → an administrator. X-User-Id and X-User-Role are passed upstream.
//   - 403 → signed in, but not an administrator.
//   - 302 → browser navigation without a valid session → redirect to login.
//   - 401 → API/XHR without a valid session.
//
// Two credential sources are accepted:
//  1. Authorization: Bearer <access-jwt>  — API clients.
//  2. session cookie                      — browser sessions. DB-backed, so it
//     keeps working after the 15-minute access token has expired.
func ForwardAuthHandler(
	jwtSvc *auth.JWTService, tokenStore *auth.TokenStore, isAdmin func(context.Context, string) bool, loginURL string,
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// 1. Bearer header (API clients / scripts).
		if h := r.Header.Get("Authorization"); strings.HasPrefix(h, "Bearer ") {
			if claims, err := jwtSvc.ValidateAccessToken(strings.TrimPrefix(h, "Bearer ")); err == nil {
				answer(w, claims.UserID, claims.Role == string(models.RoleAdmin))
				return
			}
		}

		// 2. Refresh cookie (browser session). Validated against the DB, so it
		//    survives access-token expiry — the user stays logged in.
		if c, err := r.Cookie(auth.RefreshCookieName()); err == nil && c.Value != "" {
			if userID, err := tokenStore.ValidateRefreshToken(r.Context(), c.Value); err == nil {
				answer(w, userID, isAdmin(r.Context(), userID))
				return
			}
		}

		deny(w, r, loginURL)
	}
}

// SignedIn reports whether a request carries the token of an API client or the
// session cookie of a browser.
func SignedIn(jwtSvc *auth.JWTService, tokenStore *auth.TokenStore) func(*http.Request) bool {
	return func(r *http.Request) bool {
		if token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer "); ok {
			if _, err := jwtSvc.ValidateAccessToken(token); err == nil {
				return true
			}
		}
		c, err := r.Cookie(auth.RefreshCookieName())
		if err != nil || c.Value == "" {
			return false
		}
		_, err = tokenStore.ValidateRefreshToken(r.Context(), c.Value)
		return err == nil
	}
}

func answer(w http.ResponseWriter, userID string, admin bool) {
	if !admin {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	w.Header().Set("X-User-Id", userID)
	w.Header().Set("X-User-Role", string(models.RoleAdmin))
	w.WriteHeader(http.StatusOK)
}

func deny(w http.ResponseWriter, r *http.Request, loginURL string) {
	// Real browser navigation → bounce to the login page and come back.
	if loginURL != "" && wantsHTML(r) {
		dest := loginURL
		if orig := originalURL(r); orig != "" {
			dest += "?redirect=" + url.QueryEscape(orig)
		}
		http.Redirect(w, r, dest, http.StatusFound)
		return
	}
	http.Error(w, "unauthorized", http.StatusUnauthorized)
}

// wantsHTML reports whether this looks like a top-level browser navigation
// (as opposed to an XHR/fetch from a SPA), so we only redirect humans.
func wantsHTML(r *http.Request) bool {
	if r.Header.Get("X-Requested-With") != "" {
		return false
	}
	return strings.Contains(r.Header.Get("Accept"), "text/html")
}

// originalURL rebuilds the request the user was trying to reach from the
// X-Forwarded-* headers Traefik attaches to the ForwardAuth subrequest.
func originalURL(r *http.Request) string {
	host := r.Header.Get("X-Forwarded-Host")
	if host == "" {
		return ""
	}
	proto := r.Header.Get("X-Forwarded-Proto")
	if proto == "" {
		proto = "https"
	}
	uri := r.Header.Get("X-Forwarded-Uri")
	if uri == "" {
		uri = "/"
	}
	return proto + "://" + host + uri
}
