package manifest_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/codifystudios/tidefly/internal/plane/converter"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/manifest"
	"github.com/codifystudios/tidefly/internal/plane/models"
)

func limitsOf(t *testing.T, m *manifest.ServiceManifest) runtime.Resources {
	t.Helper()
	resolved, err := manifest.Resolve(m)
	if err != nil {
		t.Fatal(err)
	}
	svc := &models.Service{ID: uuid.New(), Name: m.Metadata.Name}
	return built(t, svc, resolved, svc.Name, "n", false).Resources
}

func TestLocalContainersGetTheirLimits(t *testing.T) {
	const want = 256 * 1024 * 1024
	result, err := converter.New().Convert(context.Background(), converter.ConvertInput{Name: "s", ProjectID: "p",
		ComposeYAML: `services:
  a: {image: x, mem_limit: 256m, cpus: 0.5, mem_reservation: 64m}
  b:
    image: x
    mem_limit: 1g
    deploy: {resources: {limits: {memory: 256M, cpus: "0.5"}, reservations: {memory: 64M}}}
`})
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range result.Manifests {
		got := limitsOf(t, m)
		if got != (runtime.Resources{Memory: want, CPUs: 0.5, MemoryReservation: want / 4}) {
			t.Errorf("%s = %+v", m.Metadata.Name, got)
		}
	}
}

func TestUnusableQuantitiesAreRefused(t *testing.T) {
	const head = "apiVersion: tidefly/v1\nkind: service\nmetadata: {name: a}\nspec:\n  container:\n    image: a\n    resources: "
	if _, err := manifest.Normalize([]byte(head + "{memory: 64Mi, memoryLimit: 128Mi, cpu: 250m, cpuLimit: 1}\n")); err != nil {
		t.Error(err)
	}
	for _, bad := range []string{
		"{memoryLimit: 1MB}", "{memoryLimit: 512}", "{cpuLimit: -1}", "{cpu: NaN}",
		"{memory: 256Mi, memoryLimit: 128Mi}",
	} {
		if _, err := manifest.Normalize([]byte(head + bad + "\n")); err == nil {
			t.Errorf("%s: accepted", bad)
		}
	}
}
