package installer_test

import (
	"slices"
	"testing"

	"github.com/codifystudios/tidefly/internal/installer/setup"
)

func TestRollbackKeepsExistingData(t *testing.T) {
	if slices.Contains(setup.RollbackArgs(true), "--volumes") {
		t.Error("a failed re-run would delete the database")
	}
	if !slices.Contains(setup.RollbackArgs(false), "--volumes") {
		t.Error("a failed first run leaves its volumes behind")
	}
}
