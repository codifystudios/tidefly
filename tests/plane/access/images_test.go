package access_test

import (
	"strings"
	"testing"

	"github.com/codifystudios/tidefly/internal/plane/access"
)

// Lists show short IDs, the records keep full ones.
func TestSameImage(t *testing.T) {
	full := strings.Repeat("ab12", 16)
	if !access.SameImage("sha256:"+full, full[:12]) || !access.SameImage(full, full) {
		t.Error("one image is taken for two")
	}
	if access.SameImage(full, strings.Repeat("cd34", 3)) || access.SameImage("", full) {
		t.Error("two images are taken for one")
	}
}
