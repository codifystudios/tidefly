package installer_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/codifystudios/tidefly/internal/installer/env"
)

func TestEnsureProviderToken(t *testing.T) {
	file := filepath.Join(t.TempDir(), ".env")
	var first string
	for run := range 2 {
		if err := env.EnsureProviderToken(file); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if len(data) != len("TRAEFIK_PROVIDER_TOKEN=\n")+64 {
			t.Fatalf("run %d: env = %q", run, data)
		}
		if run > 0 && string(data) != first {
			t.Error("a second run changed the token")
		}
		first = string(data)
	}
}
