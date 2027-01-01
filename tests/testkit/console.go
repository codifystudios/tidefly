package testkit

import (
	"context"
	"io"
	"strings"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
)

// SetLogs sets the lines the container writes to stdout. One starting with "!"
// goes to stderr.
func (r *Runtime) SetLogs(name string, lines ...string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []byte
	for _, line := range lines {
		text, isErr := strings.CutPrefix(line, "!")
		head := frame(text + "\n")
		if isErr {
			head[0] = 2
		}
		out = append(out, head...)
	}
	r.logs[name] = out
}

// SetMissingLimits makes the runtime one that cannot enforce these limits.
func (r *Runtime) SetMissingLimits(limits ...string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.host.MissingLimits = limits
}

// ExecAttach is a shell that repeats what it is told.
func (r *Runtime) ExecAttach(ctx context.Context, id string, conn runtime.ExecConn) error {
	r.mu.Lock()
	err := r.Fail["ExecAttach"]
	r.mu.Unlock()
	if err != nil {
		return err
	}
	for ctx.Err() == nil {
		kind, data, err := conn.ReadMessage()
		if err != nil {
			if err == io.EOF {
				return nil
			}
			return err
		}
		if err := conn.WriteMessage(kind, append([]byte(id+"$ "), data...)); err != nil {
			return err
		}
	}
	return ctx.Err()
}
