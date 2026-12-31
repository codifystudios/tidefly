package agent

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime/remote"
	proto "github.com/codifystudios/tidefly/internal/proto"
	"google.golang.org/grpc/keepalive"
)

// WorkerConn represents an active worker connection.
// It holds the stream and pending command futures.
type WorkerConn struct {
	workerID string
	limits   atomic.Pointer[[]string]
	stream   proto.AgentService_ConnectServer
	// A stream takes one sender at a time.
	sending sync.Mutex
	done    chan struct{}

	mu      sync.Mutex
	pending map[string]*pendingCmd                     // commandID → pending
	logs    map[string]chan *proto.ContainerLogsResult // commandID → log channel
	streams map[string]*remote.Stream
}

type pendingCmd struct {
	result chan any
	err    chan error
}

func newWorkerConn(workerID string, stream proto.AgentService_ConnectServer) *WorkerConn {
	return &WorkerConn{
		workerID: workerID,
		stream:   stream,
		done:     make(chan struct{}),
		pending:  make(map[string]*pendingCmd),
		logs:     make(map[string]chan *proto.ContainerLogsResult),
		streams:  make(map[string]*remote.Stream),
	}
}

// await sends a command and waits for its result as long as ctx allows.
func (c *WorkerConn) await(ctx context.Context, msg *proto.PlaneMessage) (any, error) {
	p := &pendingCmd{
		result: make(chan any, 1),
		err:    make(chan error, 1),
	}

	c.mu.Lock()
	c.pending[msg.CommandId] = p
	c.mu.Unlock()

	defer func() {
		c.mu.Lock()
		delete(c.pending, msg.CommandId)
		c.mu.Unlock()
	}()

	if err := c.SendNoWait(msg); err != nil {
		return nil, fmt.Errorf("send command: %w", err)
	}

	select {
	case result := <-p.result:
		return result, nil
	case err := <-p.err:
		return nil, err
	case <-ctx.Done():
		return nil, fmt.Errorf("command %s: %w", msg.CommandId, ctx.Err())
	case <-c.done:
		return nil, fmt.Errorf("worker disconnected")
	}
}

// SendNoWait sends a command and returns immediately (fire and forget).
func (c *WorkerConn) SendNoWait(msg *proto.PlaneMessage) error {
	c.sending.Lock()
	defer c.sending.Unlock()
	return c.stream.Send(msg)
}

// resolveResult resolves a pending command with a typed result.
func (c *WorkerConn) resolveResult(commandID string, result any) {
	c.mu.Lock()
	p, ok := c.pending[commandID]
	c.mu.Unlock()
	if !ok {
		return
	}
	p.result <- result
}

// ── Registry ──────────────────────────────────────────────────────────────────

// Registry holds all active WorkerConn instances.
// Thread-safe — used by other manifest to send commands to workers.
type Registry struct {
	mu      sync.RWMutex
	workers map[string]*WorkerConn
}

func NewRegistry() *Registry {
	return &Registry{
		workers: make(map[string]*WorkerConn),
	}
}

// Register adds a worker connection to the registry. It ends the one before.
func (r *Registry) Register(workerID string, stream proto.AgentService_ConnectServer) *WorkerConn {
	conn := newWorkerConn(workerID, stream)
	r.mu.Lock()
	defer r.mu.Unlock()
	if old, ok := r.workers[workerID]; ok {
		old.close()
	}
	r.workers[workerID] = conn
	return conn
}

// Unregister removes a connection, unless the worker has a newer one by now.
// It reports whether the worker is left without any.
func (r *Registry) Unregister(conn *WorkerConn) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.workers[conn.workerID] != conn {
		return false
	}
	conn.close()
	delete(r.workers, conn.workerID)
	return true
}

// Disconnect ends the connection of a worker.
func (r *Registry) Disconnect(workerID string) {
	if conn, ok := r.Get(workerID); ok {
		r.Unregister(conn)
	}
}

// Get returns the WorkerConn for a worker, or nil if not connected.
func (r *Registry) Get(workerID string) (*WorkerConn, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	conn, ok := r.workers[workerID]
	return conn, ok
}

// IsConnected returns true if the worker has an active stream.
func (r *Registry) IsConnected(workerID string) bool {
	_, ok := r.Get(workerID)
	return ok
}

// ── keepalive config ──────────────────────────────────────────────────────────

func keepaliveParams() keepalive.ServerParameters {
	return keepalive.ServerParameters{
		MaxConnectionIdle: 5 * time.Minute,
		Time:              30 * time.Second,
		Timeout:           10 * time.Second,
	}
}

func keepalivePolicy() keepalive.EnforcementPolicy {
	return keepalive.EnforcementPolicy{
		MinTime:             10 * time.Second,
		PermitWithoutStream: true,
	}
}
