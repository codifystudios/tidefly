package manifest_test

import (
	"encoding/json"
	"testing"

	"github.com/codifystudios/tidefly/internal/plane/manifest"
)

const base = `{"apiVersion":"tidefly/v1","kind":"service","metadata":{"name":"web"},"spec":{"container":{"image":"nginx"},`

func resolve(t *testing.T, spec string) (*manifest.ResolvedManifest, error) {
	t.Helper()
	var m manifest.ServiceManifest
	if err := json.Unmarshal([]byte(base+spec+`}}`), &m); err != nil {
		t.Fatal(err)
	}
	return manifest.Resolve(&m)
}

func TestRestartFieldsAreChecked(t *testing.T) {
	for _, spec := range []string{
		`"scaling":{"maxRestarts":-1}`,
		`"scaling":{"restart":"never","maxRestarts":3}`,
		`"maintenance":{"restartCron":"@every 1s"}`,
		`"maintenance":{"restartCron":"* * * * * *"}`,
		`"maintenance":{"restartCron":"61 4 * * *"}`,
		`"maintenance":{"restartCron":"TZ=Europe/Berlin 0 4 * * *"}`,
	} {
		if _, err := resolve(t, spec); err == nil {
			t.Errorf("%s passes", spec)
		}
	}
	if _, err := resolve(t, `"scaling":{"maxRestarts":3},"maintenance":{"restartCron":"0 4 * * 0"}`); err != nil {
		t.Error(err)
	}
}

// Manifests stored by earlier versions may still hold the removed fields.
func TestStoredManifestWithRemovedFieldsResolves(t *testing.T) {
	r, err := resolve(t, `"alerts":{"onCrash":true},"scaling":{"restartDelay":"5s","replicas":2}`)
	if err != nil || r.Scaling.Replicas != 2 {
		t.Errorf("%+v, %v", r, err)
	}
}

// New ones are refused, so that nobody believes they work.
func TestRemovedFieldsAreRefused(t *testing.T) {
	for _, spec := range []string{
		`"alerts":{"onCrash":true}`, `"scaling":{"restartDelay":"5s"}`,
	} {
		if _, err := manifest.Normalize([]byte(base + spec + `}}`)); err == nil {
			t.Errorf("%s passes", spec)
		}
	}
}
