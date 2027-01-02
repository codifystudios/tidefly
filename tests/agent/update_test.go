package agent_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/codifystudios/tidefly/internal/agent/config"
	"github.com/codifystudios/tidefly/internal/agent/update"
)

// The pull never succeeds here: what follows it uses the runtime of the host.
func TestOnlyReleasesArePulled(t *testing.T) {
	broken := errors.New("no space left on device")
	var pulled []string
	run := update.Replace(&config.Config{}, func(_ context.Context, image string) error {
		pulled = append(pulled, image)
		return broken
	})
	for _, version := range []string{"", "latest", "v1.0.0", "1.0", "1.0.0@sha256:0", "1.0.0 x", "evil/image"} {
		if err := run(context.Background(), version); err == nil {
			t.Errorf("%q: no error", version)
		}
	}
	if len(pulled) != 0 {
		t.Fatalf("pulled %v", pulled)
	}
	if err := run(context.Background(), "0.2.0-alpha.1"); !errors.Is(err, broken) {
		t.Errorf("error: %v", err)
	}
	want := "ghcr.io/codifystudios/tidefly-agent:0.2.0-alpha.1"
	if len(pulled) != 1 || pulled[0] != want {
		t.Errorf("pulled %v", pulled)
	}
}

func TestConnectedNamesTheVersion(t *testing.T) {
	cfg := &config.Config{}
	cfg.Plane.CertFile = filepath.Join(t.TempDir(), "client.crt")
	if update.Connected(cfg, "v0.2.0") {
		t.Error("connected before the plane said so")
	}
	update.Note(cfg, "v0.2.0")
	if !update.Connected(cfg, "v0.2.0") {
		t.Error("not connected")
	}
	// The probe of a new agent must not take the one before it for itself.
	if update.Connected(cfg, "v0.3.0") {
		t.Error("another version counts")
	}
	update.Forget(cfg)
	if update.Connected(cfg, "v0.2.0") {
		t.Error("still connected")
	}
}
