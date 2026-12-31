package converter_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/codifystudios/tidefly/internal/plane/converter"
	"github.com/codifystudios/tidefly/internal/plane/manifest"
)

func TestComposeSecrets(t *testing.T) {
	const file = `
services:
  db:
    image: postgres
    environment:
      POSTGRES_PASSWORD: plain
      POSTGRES_USER: app
    x-tidefly-secrets:
      POSTGRES_PASSWORD: db-password
`
	result, err := converter.New().Convert(context.Background(), converter.ConvertInput{ComposeYAML: file})
	if err != nil {
		t.Fatal(err)
	}
	want := []manifest.EnvVar{{Name: "POSTGRES_USER", Value: "app"}, {Name: "POSTGRES_PASSWORD", Secret: "db-password"}}
	if got := result.Manifests[0].Spec.Container.Env; !slices.Equal(got, want) {
		t.Errorf("env = %v", got)
	}
	refs, err := manifest.ComposeSecrets(file)
	if err != nil || !slices.Equal(refs, want[1:]) {
		t.Errorf("ComposeSecrets() = %v, %v", refs, err)
	}
	for name, refs := range map[string]string{"no secret": `A: ""`, "bad secret": "A: ../x", "bad name": "A=B: x"} {
		bad := "services:\n  web:\n    image: nginx\n    x-tidefly-secrets:\n      " + refs + "\n"
		if _, err := manifest.ComposeSecrets(bad); !errors.Is(err, manifest.ErrInvalidManifest) {
			t.Errorf("%s: err = %v", name, err)
		}
		if _, err := converter.New().Convert(context.Background(), converter.ConvertInput{ComposeYAML: bad}); !errors.Is(err, manifest.ErrInvalidManifest) {
			t.Errorf("%s: convert err = %v", name, err)
		}
	}
}
