package manifest_test

import (
	"encoding/json"
	"testing"

	"github.com/codifystudios/tidefly/internal/plane/manifest"
	"github.com/codifystudios/tidefly/internal/plane/template"
	"github.com/codifystudios/tidefly/templates"
)

// A database deployed closed, then opened, closed and opened again, stays what
// its template says: TLS on its own port, never a web route.
func TestOpeningAndClosingKeepsProtocolAndPort(t *testing.T) {
	loader, err := template.Load(templates.Files)
	if err != nil {
		t.Fatal(err)
	}
	postgres, err := loader.Get("postgres")
	if err != nil {
		t.Fatal(err)
	}
	resolved, err := postgres.Resolve(map[string]string{
		"service_name": "db", "db_name": "d", "db_user": "u", "db_password": "p",
	}, "", false)
	if err != nil {
		t.Fatal(err)
	}
	var m manifest.ServiceManifest
	if err := json.Unmarshal([]byte(resolved.ManifestJSON), &m); err != nil {
		t.Fatal(err)
	}
	if m.Spec.Expose != nil {
		t.Fatalf("exposed = %+v", m.Spec.Expose)
	}
	for range 2 {
		m.OpenExpose(manifest.ExposeChange{Enabled: true, Domain: "DB.example.org"})
		if got := m.Spec.Expose.URL(); got != "db.example.org:443" || m.Spec.Expose.Port != 5432 {
			t.Fatalf("opened = %+v", m.Spec.Expose)
		}
		m.CloseExpose()
		if m.Spec.Expose != nil {
			t.Fatalf("closed = %+v", m.Spec.Expose)
		}
		if r, err := manifest.Resolve(&m); err != nil || r.Exposed || r.Expose.Port != 5432 {
			t.Fatalf("resolved = %+v, %v", r, err)
		}
	}
}
