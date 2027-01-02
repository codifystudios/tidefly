package runtime_test

import (
	"context"
	"testing"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
)

func checkUpdate(ctx context.Context, t *testing.T, rt runtime.Runtime) {
	t.Helper()
	if !limited() {
		return
	}
	update := func(c runtime.ResourceConfig) {
		t.Helper()
		if _, err := rt.UpdateResources(ctx, service, c); err != nil {
			t.Errorf("update %+v: %v", c, err)
		}
	}
	update(runtime.ResourceConfig{CPUCores: 0.25, MemoryMB: 128, RestartPolicy: "always"})
	limits, err := rt.GetResources(ctx, service)
	if err != nil || limits.MemoryMB != 128 || limits.CPUCores != 0.25 || limits.RestartPolicy != "always" {
		t.Errorf("limits after update: %+v, %v", limits, err)
	}
	// Only more memory, so the container keeps running.
	update(runtime.ResourceConfig{
		CPUCores: 0.5, MemoryMB: 192, MemorySwapMB: 384, DeployStrategy: "recreate",
		Autoscaling: &runtime.AutoscalingConfig{Enabled: true},
	})
	update(runtime.ResourceConfig{CPUCores: 0.5, MemoryMB: 256, MemorySwapMB: -1})
}
