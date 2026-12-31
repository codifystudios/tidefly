package nodes

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/models"
)

// A worker that does not answer in time is listed as unreachable, so that it
// cannot hold up the others.
const listTimeout = 5 * time.Second

// Containers lists those of the plane and of all workers, and names the workers
// that did not answer. Which server a container is on is set here, whatever a
// worker says.
func (n *Nodes) Containers(ctx context.Context, all bool) ([]runtime.Container, []string, error) {
	local, err := n.local.ListContainers(ctx, all)
	if err != nil {
		return nil, nil, err
	}
	var workers []models.WorkerNode
	if err := n.db.WithContext(ctx).Where("status <> ?", models.WorkerStatusRevoked).
		Order("name").Find(&workers).Error; err != nil {
		return nil, nil, fmt.Errorf("load workers: %w", err)
	}
	lists := make([][]runtime.Container, len(workers))
	failed := make([]bool, len(workers))
	var wg sync.WaitGroup
	for i, w := range workers {
		wg.Go(func() {
			ctx, cancel := context.WithTimeout(ctx, listTimeout)
			defer cancel()
			rt, err := n.Runtime(ctx, w.ID)
			if err == nil {
				lists[i], err = rt.ListContainers(ctx, all)
			}
			failed[i] = err != nil
		})
	}
	wg.Wait()

	for i := range local {
		local[i].WorkerID, local[i].WorkerName = "", ""
	}
	var unreachable []string
	for i, w := range workers {
		if failed[i] {
			unreachable = append(unreachable, w.Name)
			continue
		}
		for _, c := range lists[i] {
			c.WorkerID, c.WorkerName = w.ID, w.Name
			local = append(local, c)
		}
	}
	return slices.Clip(local), unreachable, nil
}

// Name of a worker, empty for the plane.
func (n *Nodes) Name(ctx context.Context, workerID string) string {
	if workerID == "" {
		return ""
	}
	var names []string
	n.db.WithContext(ctx).Model(&models.WorkerNode{}).Where("id = ?", workerID).Limit(1).Pluck("name", &names)
	if len(names) == 0 {
		return ""
	}
	return names[0]
}
