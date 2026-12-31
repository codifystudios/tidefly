package runtime_test

import (
	"context"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime/remote"
)

type chattyRuntime struct{ runtime.Runtime }

func (chattyRuntime) ContainerLogs(context.Context, string, runtime.LogOptions) (io.ReadCloser, error) {
	log := strings.Repeat("old line\n", 1<<20) + "last line\n"
	return io.NopCloser(strings.NewReader(log)), nil
}

func TestRemoteLogsFitAMessage(t *testing.T) {
	rt := remote.New(newLoopback(chattyRuntime{}), runtime.RuntimeDocker)
	logs, err := rt.ContainerLogs(t.Context(), "id", runtime.LogOptions{})
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(logs)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(data), "old line\n") || !strings.HasSuffix(string(data), "last line\n") {
		t.Fatalf("want whole lines up to the newest, got %d bytes", len(data))
	}
}

type unlimitedRuntime struct{ runtime.Runtime }

func (unlimitedRuntime) SystemInfo(context.Context) (runtime.SystemInfo, error) {
	return runtime.SystemInfo{MissingLimits: []string{runtime.LimitCPU}}, nil
}

func TestRemoteReportsMissingLimits(t *testing.T) {
	rt := remote.New(newLoopback(unlimitedRuntime{}), runtime.RuntimeDocker)
	info, err := rt.SystemInfo(t.Context())
	if err != nil || !slices.Equal(info.MissingLimits, []string{runtime.LimitCPU}) {
		t.Fatalf("%v, %v", info.MissingLimits, err)
	}
}

type envRuntime struct {
	runtime.Runtime
	got *[]string
}

func (r envRuntime) CreateContainer(_ context.Context, spec runtime.ContainerSpec) error {
	*r.got = spec.Env
	return nil
}

func TestRemoteKeepsTheEnvironment(t *testing.T) {
	var got []string
	rt := remote.New(newLoopback(envRuntime{got: &got}), runtime.RuntimeDocker)
	want := []string{"PASSWORD=a=b c"}
	if err := rt.CreateContainer(t.Context(), runtime.ContainerSpec{Name: "web", Env: want}); err != nil || !slices.Equal(got, want) {
		t.Fatalf("%v, %v", got, err)
	}
}
