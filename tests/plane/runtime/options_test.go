package runtime_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/manifest"
)

// The argument chooses the base image and the command, the target leaves out
// the last stage.
func checkBuildOptions(ctx context.Context, t *testing.T, rt runtime.Runtime) {
	t.Helper()
	const file = "ARG BASE=none\nFROM ${BASE} AS wanted\nARG WORD=none\nRUN echo $WORD > /word\n" +
		"CMD [\"cat\", \"/word\"]\nFROM wanted\nCMD [\"false\"]\n"
	opts := runtime.BuildOptions{
		Target: "wanted", Args: map[string]string{"BASE": "docker.io/library/alpine:3", "WORD": "hello"},
	}
	if err := rt.BuildImage(ctx, "localhost/vt-contract:latest", file, opts); err != nil {
		t.Errorf("build with args: %v", err)
		return
	}
	in, err := rt.InspectImage(ctx, "localhost/vt-contract:latest")
	if err != nil || !slices.Equal(in.Cmd, []string{"cat", "/word"}) {
		t.Errorf("target: %+v, %v", in, err)
	}
}

// A container that keeps failing is left after its restarts.
func checkRestartLimit(ctx context.Context, t *testing.T, rt runtime.Runtime) {
	t.Helper()
	const name = "vt-contract-late"
	spec := runtime.ContainerSpec{
		Name: name, Image: "docker.io/library/alpine:3", Args: []string{"false"},
		Network: network, Restart: "on-failure", MaxRestarts: 2,
	}
	if err := rt.CreateContainer(ctx, spec); err != nil {
		t.Errorf("create with a limit: %v", err)
		return
	}
	defer func() { _ = rt.DeleteContainer(context.WithoutCancel(ctx), name, true) }()
	var list []runtime.Container
	for deadline := time.Now().Add(time.Minute); time.Now().Before(deadline); time.Sleep(time.Second) {
		d, err := rt.GetContainer(ctx, name)
		if err != nil {
			t.Error(err)
			return
		}
		list = []runtime.Container{d.Container}
		retrying, gaveUp := manifest.RestartLimit(ctx, rt, 2, list)
		if gaveUp && !retrying {
			return
		}
	}
	t.Errorf("the runtime never gave up: %+v", list)
}
