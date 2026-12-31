package manifest_test

import (
	"slices"
	"testing"

	"github.com/codifystudios/tidefly/internal/plane/manifest"
)

func TestCheckAllow(t *testing.T) {
	got, err := manifest.CheckAllow([]string{" 203.0.113.7", "10.1.2.3/8", "2001:db8::1/32", "::1"})
	want := []string{"203.0.113.7/32", "10.0.0.0/8", "2001:db8::/32", "::1/128"}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("got %v, %v", got, err)
	}
	for _, bad := range []string{"", "example.org", "10.0.0.1/33", "fe80::1%eth0", "1.2.3.4)"} {
		if _, err := manifest.CheckAllow([]string{bad}); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	if _, err := manifest.CheckAllow(make([]string, 51)); err == nil {
		t.Error("no limit")
	}
}

func TestClosingKeepsTheAllowedAddresses(t *testing.T) {
	m := &manifest.ServiceManifest{}
	m.Metadata.Name = "db"
	m.Spec.Container.Image = "redis"
	m.OpenExpose(manifest.ExposeChange{Port: 6379, Allow: []string{"203.0.113.7/32"}})
	m.CloseExpose()

	m.OpenExpose(manifest.ExposeChange{})
	if !slices.Equal(m.Spec.Expose.Allow, []string{"203.0.113.7/32"}) {
		t.Fatalf("opening again opened to all: %v", m.Spec.Expose.Allow)
	}
	m.OpenExpose(manifest.ExposeChange{Allow: []string{}})
	if len(m.Spec.Expose.Allow) != 0 {
		t.Errorf("an empty list did not open to all: %v", m.Spec.Expose.Allow)
	}
	m.CloseExpose()
	m.OpenExpose(manifest.ExposeChange{})
	if len(m.Spec.Expose.Allow) != 0 {
		t.Errorf("a removed list came back: %v", m.Spec.Expose.Allow)
	}
}
