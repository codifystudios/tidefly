package manifest_test

import (
	"errors"
	"testing"

	"github.com/codifystudios/tidefly/internal/plane/manifest"
)

func TestDeployVariables(t *testing.T) {
	ok := []manifest.EnvVar{{Name: "A", Value: "1"}}
	if err := manifest.CheckDeployEnv(manifest.DeployInput{Image: "nginx", Env: ok}); err != nil {
		t.Error(err)
	}
	for name, in := range map[string]manifest.DeployInput{
		"with manifest":      {Manifest: "kind: service", Env: ok},
		"with manifest_json": {ManifestJSON: "{}", Env: ok},
		"with compose":       {ComposeYAML: "services: {}", Env: ok},
		"no name":            {Image: "nginx", Env: []manifest.EnvVar{{Value: "1"}}},
		"name with =":        {Image: "nginx", Env: []manifest.EnvVar{{Name: "A=", Value: "1"}}},
		"value and secret":   {Image: "nginx", Env: []manifest.EnvVar{{Name: "A", Value: "1", Secret: "a"}}},
	} {
		if err := manifest.CheckDeployEnv(in); !errors.Is(err, manifest.ErrInvalidManifest) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}
