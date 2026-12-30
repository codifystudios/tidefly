package runtime_test

import (
	"context"
	"testing"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
)

// What the cleanup of unused images relies on.
func checkImageRemoval(ctx context.Context, t *testing.T, rt runtime.Runtime) {
	t.Helper()
	const tag, name = "localhost/vt-loaded:latest", "vt-contract-loaded"
	if id, err := rt.ImageID(ctx, tag); err != nil || id != "" {
		t.Errorf("missing image: %q, %v", id, err)
	}
	file := "FROM docker.io/library/alpine:3\nCMD [\"sleep\", \"600\"]\n"
	if err := rt.BuildImage(ctx, tag, file, runtime.BuildOptions{}); err != nil {
		t.Errorf("build: %v", err)
		return
	}
	if id, err := rt.ImageID(ctx, tag); err != nil || id == "" {
		t.Errorf("built image: %q, %v", id, err)
	}
	if err := rt.CreateContainer(ctx, runtime.ContainerSpec{Name: name, Image: tag, Network: network}); err != nil {
		t.Errorf("create: %v", err)
		return
	}
	defer func() {
		ctx := context.WithoutCancel(ctx)
		_ = rt.DeleteContainer(ctx, name, true)
		_ = rt.DeleteImage(ctx, tag, false)
	}()
	if err := rt.StopContainer(ctx, name, runtime.StopOptions{}); err != nil {
		t.Errorf("stop: %v", err)
	}
	if err := rt.DeleteImage(ctx, tag, false); err == nil {
		t.Error("an image was removed from under a stopped container")
	}
}
