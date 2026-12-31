package converter_test

import (
	"context"
	"testing"

	"github.com/codifystudios/tidefly/internal/plane/converter"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/manifest"
	"github.com/codifystudios/tidefly/internal/plane/models"
)

const stack = `services:
  web: {image: nginx, ports: ["8000:80"]}
  api: {image: nginx, ports: ["9000:9000"]}
  db: {image: postgres}
`

func TestComposeStack(t *testing.T) {
	result, err := converter.New().Convert(context.Background(), converter.ConvertInput{
		Type: converter.SourceCompose, ComposeYAML: stack, Name: "shop",
		ProjectID: "0123456789", Domain: "shop.example.com", Expose: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"api", "db", "web"}
	if len(result.Manifests) != len(want) {
		t.Fatalf("manifests = %d", len(result.Manifests))
	}
	for i, m := range result.Manifests {
		if m.Metadata.Name != "shop-"+want[i] || m.Spec.Link.Alias != want[i] ||
			m.Spec.Link.Network != "tidefly_stack_01234567_shop" {
			t.Errorf("%d: %s %+v", i, m.Metadata.Name, m.Spec.Link)
		}
		if exposed := m.Spec.Expose != nil; exposed != (want[i] == "web") {
			t.Errorf("%s exposed = %v", want[i], exposed)
		}
	}
}

func TestUserManifestsCannotLink(t *testing.T) {
	result, err := converter.New().Convert(context.Background(), converter.ConvertInput{
		ManifestJSON: `{"apiVersion":"tidefly/v1","kind":"service","metadata":{"name":"x"},` +
			`"spec":{"container":{"image":"nginx"},"Link":{"network":"other","alias":"db"}}}`,
	})
	if err != nil {
		t.Fatal(err)
	}
	if link := result.Manifests[0].Spec.Link; link != nil {
		t.Errorf("link = %+v", link)
	}
}

func TestComposeSingleService(t *testing.T) {
	result, err := converter.New().Convert(context.Background(), converter.ConvertInput{
		Type: converter.SourceCompose, Name: "one",
		ComposeYAML: `services: {job: {image: alpine, restart: "no"}}`,
	})
	if err != nil {
		t.Fatal(err)
	}
	m := result.Manifests[0]
	resolved, err := manifest.Resolve(m)
	if err != nil {
		t.Fatal(err)
	}
	if m.Spec.Link != nil {
		t.Error("a single service is linked, so it cannot run on a worker")
	}
	if spec := built(t, &models.Service{Name: "one"}, resolved, "one", "n", false); spec.Healthcheck != nil || spec.Restart != "no" {
		t.Errorf("healthcheck = %+v, restart = %q", spec.Healthcheck, spec.Restart)
	}
}

// built gives the spec of a container that needs no secrets.
func built(
	t *testing.T, svc *models.Service, r *manifest.ResolvedManifest, name, network string, isPodman bool,
) runtime.ContainerSpec {
	t.Helper()
	spec, err := manifest.Container(svc, r, name, network, isPodman)
	if err != nil {
		t.Fatal(err)
	}
	return spec
}
