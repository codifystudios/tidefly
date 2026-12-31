package runtime_test

import (
	"context"
	"strings"
	"testing"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
)

// checkCommands covers the shell and commands run for their output.
func checkCommands(ctx context.Context, t *testing.T, rt runtime.Runtime) {
	t.Helper()
	checkExec(ctx, t, rt)
	checkOutput(ctx, t, rt, service)
}

// checkOutput covers running a command for its output, which workers cannot do.
func checkOutput(ctx context.Context, t *testing.T, rt runtime.Runtime, id string) {
	t.Helper()
	commander, ok := rt.(runtime.Commander)
	if !ok {
		if !overWorker() {
			t.Error("the runtime cannot run commands")
		}
		return
	}
	out, err := commander.Output(ctx, id, []string{"sh", "-c", "echo out; echo err >&2"})
	if err != nil || strings.TrimSpace(string(out)) != "out" {
		t.Errorf("output = %q, %v", out, err)
	}
	if _, err := commander.Output(ctx, id, []string{"sh", "-c", "exit 3"}); err == nil {
		t.Error("a command that failed is no error")
	}
}
