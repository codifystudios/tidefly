package nodes

import (
	"context"
	"log/slog"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/models"
)

const watchEvery = 5 * time.Second

// Server is the plane, with an empty ID, or a connected worker.
type Server struct {
	ID, Name string
	Runtime  runtime.Runtime
}

// Watch runs one watch for the plane and one for each connected worker until ctx
// ends. A watch of a worker is canceled when it disconnects, and one that
// returns is started again.
func (n *Nodes) Watch(ctx context.Context, watch func(context.Context, Server)) {
	var (
		mu      sync.Mutex
		wg      sync.WaitGroup
		running = map[string]context.CancelFunc{}
	)
	defer wg.Wait()
	ticker := time.NewTicker(watchEvery)
	defer ticker.Stop()
	for {
		servers := n.connected(ctx)
		mu.Lock()
		for id := range maps.Clone(running) {
			if !slices.ContainsFunc(servers, func(s Server) bool { return s.ID == id }) {
				running[id]()
				delete(running, id)
			}
		}
		for _, server := range servers {
			if running[server.ID] != nil {
				continue
			}
			one, cancel := context.WithCancel(ctx)
			running[server.ID] = cancel
			wg.Go(func() {
				watch(one, server)
				mu.Lock()
				defer mu.Unlock()
				// Canceled ones are gone from the map already.
				if one.Err() == nil {
					delete(running, server.ID)
					cancel()
				}
			})
		}
		mu.Unlock()
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// connected lists the servers that can be watched right now.
func (n *Nodes) connected(ctx context.Context) []Server {
	servers := []Server{{Runtime: n.local}}
	var workers []models.WorkerNode
	if err := n.db.WithContext(ctx).Where("status <> ?", models.WorkerStatusRevoked).Find(&workers).Error; err != nil {
		if ctx.Err() == nil {
			slog.Warn("load workers to watch", "error", err)
		}
		return servers
	}
	for _, w := range workers {
		if rt, err := n.Runtime(ctx, w.ID); err == nil {
			servers = append(servers, Server{ID: w.ID, Name: w.Name, Runtime: rt})
		}
	}
	return servers
}
