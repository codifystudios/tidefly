package manifest

import (
	"context"
	"errors"
	"time"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
)

// ErrGaveUp marks a service whose container used up its restarts.
var ErrGaveUp = errors.New("gave up after too many restarts")

// restartSettle is how long a runtime may take to restart a container that just
// failed. Replacing it in that time would start the count anew.
const restartSettle = 2 * time.Second

// RestartLimit looks at the containers of a service that are not running:
// retrying while the runtime still restarts one of them, gaveUp once it has
// stopped doing so.
func RestartLimit(
	ctx context.Context, rt runtime.Runtime, limit int, containers []runtime.Container,
) (retrying, gaveUp bool) {
	if limit <= 0 {
		return false, false
	}
	for _, c := range containers {
		if c.Status == runtime.StatusRunning {
			continue
		}
		d, err := rt.GetContainer(ctx, c.ID)
		if err == nil && d.ExitCode != 0 && d.Restarts < limit && d.State == string(runtime.StatusExited) {
			select {
			case <-ctx.Done():
				return true, gaveUp
			case <-time.After(restartSettle):
			}
			d, err = rt.GetContainer(ctx, c.ID)
		}
		switch {
		case err != nil:
		case d.State == string(runtime.StatusRestarting), d.State == string(runtime.StatusRunning):
			retrying = true
		case d.ExitCode != 0 && d.Restarts >= limit:
			gaveUp = true
		}
	}
	return retrying, gaveUp
}
