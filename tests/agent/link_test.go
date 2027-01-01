package agent_test

import (
	"testing"

	"github.com/codifystudios/tidefly/internal/agent/agent"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/workerlink"
)

// A gateway reaches the port of its own service only, Traefik any service.
func TestWhatTheLinkReaches(t *testing.T) {
	// The port 20002 belonged to "db" before "web" got it.
	containers := []runtime.Container{
		{Labels: map[string]string{runtime.LabelServiceID: "db", workerlink.LabelHostPort: "20001"}},
		{Labels: map[string]string{runtime.LabelServiceID: "web", workerlink.LabelHostPort: "20002"}},
		{Labels: map[string]string{}},
	}
	for name, c := range map[string]struct {
		port    int
		service string
		want    bool
	}{
		"its own service":       {20001, "db", true},
		"another service":       {20002, "db", false},
		"a port of no service":  {3306, "db", false},
		"Traefik":               {20002, "", true},
		"Traefik, no container": {3306, "", false},
	} {
		if got := agent.Publishes(containers, c.port, c.service); got != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}
