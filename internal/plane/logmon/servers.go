package logmon

import (
	"context"
	"sync"

	"github.com/codifystudios/tidefly/internal/plane/nodes"
	"github.com/codifystudios/tidefly/internal/plane/notification"
	"github.com/codifystudios/tidefly/internal/plane/platform/config"
	"github.com/codifystudios/tidefly/internal/plane/platform/logger"
)

// WatchAll follows the logs on the plane and on the workers.
func WatchAll(
	ctx context.Context, n *nodes.Nodes, log *logger.Logger, cfg config.LogWatcherConfig,
	notifSvc *notification.Service, notifierSvc *notification.Notifier,
) {
	// Each server keeps its watcher, so that what was read is not reported again
	// after a worker reconnects.
	var mu sync.Mutex
	watchers := map[string]*Watcher{}
	n.Watch(ctx, func(ctx context.Context, server nodes.Server) {
		mu.Lock()
		w := watchers[server.ID]
		if w == nil {
			w = New(server.Runtime, log, cfg, notifSvc, notifierSvc)
			w.server = server.Name
			watchers[server.ID] = w
		}
		w.rt = server.Runtime
		mu.Unlock()
		w.Run(ctx)
	})
}
