package dbaccess

import (
	"encoding/json"
	"net"
	"net/http"
	"strconv"

	"github.com/codifystudios/tidefly/internal/plane/gateway"
	"github.com/codifystudios/tidefly/internal/plane/models"
)

// Handler gives a gateway its certificate, allowed addresses and database, and
// nothing about any other.
func (m *Manager) Handler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token := r.Header.Get(gateway.TokenHeader)
		var row models.DatabasePort
		if token == "" || m.db.WithContext(r.Context()).First(&row, "token_hash = ?", hashOf(token)).Error != nil {
			http.NotFound(w, r)
			return
		}
		services, err := m.services(r.Context())
		if err != nil {
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
			return
		}
		for _, svc := range services {
			if svc.ID != row.ServiceID {
				continue
			}
			want, ok := m.wanted(r.Context(), svc)
			if !ok {
				break
			}
			cert, key, err := certificate(m.opts.ACMEFile, want.expose.Domain)
			if err != nil {
				// The gateway keeps the one it has.
				http.Error(w, err.Error(), http.StatusServiceUnavailable)
				return
			}
			config := gateway.Config{
				Cert: cert, Key: key, Allow: want.expose.Allow, BackendCert: row.Cert,
				Backend: net.JoinHostPort(svc.Name, strconv.Itoa(want.expose.Port)),
			}
			if svc.WorkerID != "" {
				if err := m.tunnel(r.Context(), &svc, &config); err != nil {
					http.Error(w, err.Error(), http.StatusServiceUnavailable)
					return
				}
			}
			m.report(svc.ID, r.URL.Query().Get("state"))
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(config)
			return
		}
		// Closed: the gateway refuses everybody until it is removed.
		http.NotFound(w, r)
	}
}
