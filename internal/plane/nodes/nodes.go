// Package nodes picks the runtime of the server a service runs on.
package nodes

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"

	"github.com/codifystudios/tidefly/internal/plane/agent"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/models"
)

var (
	// ErrOffline marks a worker that cannot be reached right now.
	ErrOffline = errors.New("worker is offline")
	// ErrGone marks a worker that was revoked or deleted. It never comes back.
	ErrGone = errors.New("worker is gone")
)

// Nodes are the plane and its workers.
type Nodes struct {
	db     *gorm.DB
	local  runtime.Runtime
	client *agent.Client
}

func New(db *gorm.DB, local runtime.Runtime, client *agent.Client) *Nodes {
	return &Nodes{db: db, local: tracked{Runtime: local, db: db}, client: client}
}

// Local is the runtime of the plane.
func (n *Nodes) Local() runtime.Runtime { return n.local }

// Runtime is the runtime of a worker, of the plane for an empty ID. There is no
// fallback: what belongs on a worker must not be done on another server.
func (n *Nodes) Runtime(ctx context.Context, workerID string) (runtime.Runtime, error) {
	if workerID == "" {
		return n.local, nil
	}
	var workers []models.WorkerNode
	if err := n.db.WithContext(ctx).
		Where("id = ? AND status <> ?", workerID, models.WorkerStatusRevoked).
		Limit(1).Find(&workers).Error; err != nil {
		return nil, fmt.Errorf("load worker %s: %w", workerID, err)
	}
	if len(workers) == 0 {
		return nil, fmt.Errorf("%w: %s", ErrGone, workerID)
	}
	if n.client == nil || !n.client.IsConnected(workerID) {
		return nil, fmt.Errorf("%w: %s", ErrOffline, workers[0].Name)
	}
	rt := FixedPorts(n.client.Runtime(workerID, runtime.RuntimeType(workers[0].RuntimeType)))
	return tracked{Runtime: rt, db: n.db, workerID: workerID}, nil
}
