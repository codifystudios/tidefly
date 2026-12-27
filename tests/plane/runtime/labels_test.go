package runtime_test

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
)

func TestPrunable(t *testing.T) {
	cutoff := time.Now()
	old, young := cutoff.Add(-time.Hour), cutoff.Add(time.Hour)
	ours := map[string]string{runtime.LabelServiceID: "a1"}
	infra := map[string]string{runtime.LabelInternal: runtime.LabelTrue, runtime.LabelServiceID: "a1"}

	tests := []struct {
		name   string
		labels map[string]string
		status runtime.ContainerStatus
		made   time.Time
		want   bool
	}{
		{"deployed and exited", ours, runtime.StatusExited, old, true},
		{"deployed and stopped", ours, runtime.StatusStopped, old, true},
		{"deployed but running", ours, runtime.StatusRunning, old, false},
		{"deployed but new", ours, runtime.StatusExited, young, false},
		{"not ours", map[string]string{"com.docker.compose.project": "x"}, runtime.StatusExited, old, false},
		{"unlabelled", nil, runtime.StatusExited, old, false},
		{"own infrastructure", infra, runtime.StatusExited, old, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := runtime.Container{Labels: tt.labels, Status: tt.status, Created: tt.made}
			if got := runtime.Prunable(c, cutoff); got != tt.want {
				t.Errorf("Prunable() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestComposeUsesInternalLabel(t *testing.T) {
	for _, name := range []string{"docker-compose.yaml", "docker-compose.dev.yaml"} {
		data, err := os.ReadFile("../../../internal/installer/assets/" + name)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(data), runtime.LabelInternal+`: "true"`) {
			t.Errorf("%s does not mark its containers with %s", name, runtime.LabelInternal)
		}
	}
}
