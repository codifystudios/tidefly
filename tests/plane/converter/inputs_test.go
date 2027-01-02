package converter_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/codifystudios/tidefly/internal/plane/converter"
)

func from(t *testing.T, in converter.ConvertInput) (*converter.Result, error) {
	t.Helper()
	return converter.New().Convert(context.Background(), in)
}

func TestWhatIsRefused(t *testing.T) {
	for want, in := range map[string]converter.ConvertInput{
		"cannot detect":            {},
		"unsupported source type":  {Type: "tarball"},
		"invalid JSON":             {ManifestJSON: "{"},
		"metadata.name":            {ManifestJSON: `{"kind":"service"}`},
		"spec.compose is required": {ManifestJSON: `{"kind":"stack","metadata":{"name":"s"}}`},
		"compose yaml is required": {Type: converter.SourceCompose},
		"parse yaml":               {ComposeYAML: "services: ["},
		"no services found":        {ComposeYAML: "services: {}"},
		"git_url is required":      {Type: converter.SourceGit},
	} {
		if _, err := from(t, in); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%+v: %v, want %q", in, err, want)
		}
	}
}

func TestAManifestThatBuilds(t *testing.T) {
	got, err := from(t, converter.ConvertInput{ManifestJSON: `{"kind":"service","metadata":{"name":"api"},
		"spec":{"container":{"build":{"dockerfileInline":"FROM alpine:3","target":"run","args":{"A":"1"}}}}}`})
	if err != nil {
		t.Fatal(err)
	}
	if !got.HasBuild() || got.BuildTag != "localhost/tidefly/api:latest" || got.InlineDockerfile != "FROM alpine:3" ||
		got.Target != "run" || got.BuildArgs["A"] != "1" || got.DockerfilePath != "Dockerfile" {
		t.Errorf("build: %+v", got)
	}
}

func TestComposeVariables(t *testing.T) {
	for name, env := range map[string]string{
		"list": "[\"A=1\", \"B=x=y\", \"C\"]",
		"map":  "{A: 1, B: \"x=y\", C: null}",
	} {
		got, err := from(t, converter.ConvertInput{
			Name:        "shop",
			ComposeYAML: "services:\n  web:\n    image: nginx:1.29\n    environment: " + env + "\n",
		})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		var have []string
		for _, e := range got.Manifests[0].Spec.Container.Env {
			have = append(have, e.Name+":"+e.Value)
		}
		slices.Sort(have)
		if want := []string{"A:1", "B:x=y", "C:"}; !slices.Equal(have, want) {
			t.Errorf("%s: %q, want %q", name, have, want)
		}
	}
}
