package manifest_test

import (
	"testing"

	"github.com/codifystudios/tidefly/internal/plane/manifest"
)

func TestWhatTakesANewContainer(t *testing.T) {
	web := manifest.ExposeSpec{Port: 80}
	db := manifest.ExposeSpec{Protocol: manifest.ProtocolMySQL}
	for name, c := range map[string]struct {
		before   *manifest.ExposeSpec
		after    manifest.ExposeSpec
		onWorker bool
		want     bool
	}{
		"web opened":                   {after: web, want: true},
		"web saved again":              {before: &web, after: web},
		"database on the plane opened": {after: db},
		"database on a worker opened":  {after: db, onWorker: true, want: true},
		"database on a worker saved":   {before: &db, after: db, onWorker: true},
		"another port on a worker":     {before: &web, after: manifest.ExposeSpec{Port: 81}, onWorker: true, want: true},
	} {
		if got := manifest.NewContainer(c.before, c.after, c.onWorker); got != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}
