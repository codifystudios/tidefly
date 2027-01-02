package version_test

import (
	"testing"

	"github.com/codifystudios/tidefly/internal/plane/platform/version"
)

func TestWhichReleaseIsOffered(t *testing.T) {
	tags := []string{"v0.2.0-alpha.2", "v0.1.0", "v0.2.0-alpha.10", "v0.1.1"}
	for current, want := range map[string]string{
		"v0.2.0-alpha.1": "v0.2.0-alpha.10",
		"0.2.0-alpha.1":  "v0.2.0-alpha.10",
		"v0.1.0":         "v0.1.1",
		"dev":            "v0.1.1",
	} {
		if got := version.Offered(tags, current); got != want {
			t.Errorf("%s is offered %q, want %q", current, got, want)
		}
	}
	if got := version.Offered([]string{"v0.3.0", "v0.2.0-rc.1"}, "v0.2.0-alpha.1"); got != "v0.3.0" {
		t.Errorf("a pre-release is offered %q, want the stable one", got)
	}
	if got := version.Offered([]string{"v0.2.0-alpha.1"}, "v0.1.0"); got != "" {
		t.Errorf("a stable server is offered %q", got)
	}
}
