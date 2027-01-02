package agentconfig_test

import (
	"strings"
	"testing"
	"time"

	"github.com/codifystudios/tidefly/internal/agent/config"
)

func TestConfigFromTheEnvironment(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("PLANE_ENDPOINT", "")
	t.Setenv("PLANE_TOKEN", "")
	t.Setenv("PLANE_CERT_FILE", "/nowhere/client.crt")
	_, err := config.Load()
	if err == nil || !strings.Contains(err.Error(), "PLANE_ENDPOINT") || !strings.Contains(err.Error(), "PLANE_TOKEN") {
		t.Fatalf("an empty configuration: %v", err)
	}
	t.Setenv("PLANE_ENDPOINT", "plane.example.com:7443")
	t.Setenv("PLANE_TOKEN", "tfy_reg_x")
	t.Setenv("PLANE_RETRY_DELAY", "not a time")
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Plane.RetryDelay != 5*time.Second || cfg.Plane.DialTimeout != 10*time.Second ||
		cfg.Runtime.Type != "docker" || cfg.CertDir() != "/nowhere" || cfg.Agent.Name == "" {
		t.Errorf("defaults: %+v", cfg)
	}
	if s := cfg.String(); strings.Contains(s, "tfy_reg_x") {
		t.Errorf("the token is printed: %s", s)
	}
}
