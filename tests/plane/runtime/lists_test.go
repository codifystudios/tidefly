package runtime_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
)

// What there is on the server, by name.
func checkLists(ctx context.Context, t *testing.T, rt runtime.Runtime) {
	t.Helper()
	images, err := rt.ListImages(ctx)
	if err != nil || !slices.ContainsFunc(images, func(i runtime.Image) bool {
		return i.ID != "" && strings.Contains(strings.Join(i.Tags, " "), "alpine")
	}) {
		t.Errorf("images: %+v, %v", images, err)
	}
	volumes, err := rt.ListVolumes(ctx)
	if err != nil || !slices.ContainsFunc(volumes, func(v runtime.Volume) bool { return v.Name == "vt-contract-data" }) {
		t.Errorf("volumes: %+v, %v", volumes, err)
	}
	networks, err := rt.ListNetworks(ctx)
	if err != nil || !slices.ContainsFunc(networks, func(n runtime.Network) bool { return n.Name == network }) {
		t.Errorf("networks: %+v, %v", networks, err)
	}
}
