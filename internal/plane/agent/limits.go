package agent

import (
	"context"
	"sync"
	"time"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/models"
)

// addMissingLimits fills in what the connected workers cannot enforce.
func (c *Client) addMissingLimits(ctx context.Context, workers []models.WorkerNode) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	var wg sync.WaitGroup
	for i := range workers {
		w := &workers[i]
		conn, err := c.conn(w.ID)
		if err != nil {
			continue
		}
		wg.Go(func() {
			w.MissingLimits = conn.missingLimits(func() ([]string, error) {
				info, err := c.Runtime(w.ID, runtime.RuntimeType(w.RuntimeType)).SystemInfo(ctx)
				return info.MissingLimits, err
			})
		})
	}
	wg.Wait()
}

// missingLimits asks once for each connection.
func (w *WorkerConn) missingLimits(ask func() ([]string, error)) []string {
	if known := w.limits.Load(); known != nil {
		return *known
	}
	missing, err := ask()
	if err != nil {
		return nil
	}
	w.limits.Store(&missing)
	return missing
}
