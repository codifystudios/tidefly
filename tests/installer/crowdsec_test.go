package installer_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/codifystudios/tidefly/internal/installer/env"
)

func TestEnableCrowdSec(t *testing.T) {
	file := filepath.Join(t.TempDir(), ".env")
	// What the steps before leave behind.
	if err := os.WriteFile(file, []byte("APP_PORT=8181\nCOMPOSE_PROFILES=\nCROWDSEC_BOUNCER=false\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var first string
	for run := range 2 {
		if err := env.EnableCrowdSec(file); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		got := string(data)
		for _, want := range []string{"APP_PORT=8181\n", "COMPOSE_PROFILES=crowdsec\n", "CROWDSEC_BOUNCER=true\n"} {
			if strings.Count(got, want) != 1 {
				t.Fatalf("run %d: %q is not there once:\n%s", run, want, got)
			}
		}
		_, key, _ := strings.Cut(got, "CROWDSEC_API_KEY=")
		key, _, _ = strings.Cut(key, "\n")
		if len(key) != 64 {
			t.Fatalf("run %d: key = %q", run, key)
		}
		if run > 0 && key != first {
			t.Error("a second run changed the key")
		}
		first = key
	}
}
