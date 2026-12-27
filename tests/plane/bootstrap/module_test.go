package bootstrap_test

import (
	"testing"

	"github.com/codifystudios/tidefly/internal/plane/bootstrap"
	"go.uber.org/fx"
)

func TestGraphIsComplete(t *testing.T) {
	if err := fx.ValidateApp(bootstrap.Module(), bootstrap.Serve()); err != nil {
		t.Fatal(err)
	}
}
