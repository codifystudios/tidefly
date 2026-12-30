package version_test

import (
	"testing"

	"github.com/codifystudios/tidefly/internal/plane/platform/version"
)

func TestGreater(t *testing.T) {
	tests := []struct {
		name string
		a, b string
		want bool
	}{
		{name: "alpha.10 is newer than alpha.9", a: "0.2.0-alpha.10", b: "0.2.0-alpha.9", want: true},
		{name: "alpha.9 is not newer than alpha.10", a: "0.2.0-alpha.9", b: "0.2.0-alpha.10", want: false},
		{name: "release is newer than rc", a: "1.0.0", b: "1.0.0-rc.1", want: true},
		{name: "rc is not newer than release", a: "1.0.0-rc.1", b: "1.0.0", want: false},
		{name: "rc.2 is newer than rc.1", a: "1.0.0-rc.2", b: "1.0.0-rc.1", want: true},
		{name: "numeric prerelease is older than text", a: "1.0.0-1", b: "1.0.0-alpha", want: false},
		{name: "text prerelease is newer than numeric", a: "1.0.0-alpha", b: "1.0.0-1", want: true},
		{name: "more prerelease identifiers are newer", a: "1.0.0-alpha.1", b: "1.0.0-alpha", want: true},
		{name: "fewer prerelease identifiers are older", a: "1.0.0-alpha", b: "1.0.0-alpha.1", want: false},
		{name: "core wins over prerelease", a: "1.0.1-alpha.1", b: "1.0.0", want: true},
		{name: "equal versions are not greater", a: "1.0.0-alpha.1", b: "1.0.0-alpha.1", want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := version.Greater(tt.a, tt.b); got != tt.want {
				t.Fatalf("Greater(%q, %q) = %v, want %v", tt.a, tt.b, got, tt.want)
			}
		})
	}
}
