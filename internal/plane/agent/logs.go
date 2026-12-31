package agent

import (
	"context"
	"log/slog"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime/remote"
	agentpb "github.com/codifystudios/tidefly/internal/proto"
)

// StreamLogs asks a worker for the lines of a container. The channel closes
// after the last one, when the connection ends, or when ctx does.
func (c *Client) StreamLogs(
	ctx context.Context, workerID, containerID string, follow bool, tailLines int32,
) (<-chan *agentpb.ContainerLogsResult, error) {
	conn, err := c.conn(workerID)
	if err != nil {
		return nil, err
	}

	id := cmdID()
	ch := conn.OpenLog(id)
	err = conn.SendNoWait(&agentpb.PlaneMessage{
		CommandId: id,
		WorkerId:  workerID,
		Payload: &agentpb.PlaneMessage_StreamLogs{StreamLogs: &agentpb.CmdStreamLogs{
			ContainerId: containerID, Follow: follow, TailLines: tailLines,
		}},
	})
	if err != nil {
		conn.EndLog(id, "")
		return nil, err
	}

	context.AfterFunc(ctx, func() {
		// The worker would follow the log until the container ends.
		if conn.EndLog(id, "") {
			c.cancel(conn, workerID, id)
		}
	})
	return ch, nil
}

// cancel tells the worker to give up a command nobody waits for anymore, so
// that it cannot take effect after a later one.
func (c *Client) cancel(conn *WorkerConn, workerID, id string) {
	err := conn.SendNoWait(&agentpb.PlaneMessage{
		CommandId: cmdID(),
		WorkerId:  workerID,
		Payload: &agentpb.PlaneMessage_Runtime{
			Runtime: &agentpb.CmdRuntime{Method: remote.MethodCancel, Args: []byte(id)},
		},
	})
	if err != nil {
		slog.Warn("agent server: cancel not sent", "worker_id", workerID, "error", err)
	}
}

// OpenLog returns the channel for the lines of a command.
func (c *WorkerConn) OpenLog(commandID string) chan *agentpb.ContainerLogsResult {
	ch := make(chan *agentpb.ContainerLogsResult, 100)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.logs[commandID] = ch
	return ch
}

// PushLog forwards a line. It holds the lock while sending, so that the channel
// is not closed underneath, and drops the line of a reader that is behind.
func (c *WorkerConn) PushLog(line *agentpb.ContainerLogsResult) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if ch, ok := c.logs[line.CommandId]; ok {
		offer(ch, line)
	}
}

// EndLog closes the stream of a command, after a last line saying why it
// failed, if it did. It reports whether there was one.
func (c *WorkerConn) EndLog(commandID, failure string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	ch, ok := c.logs[commandID]
	if !ok {
		return false
	}
	if failure != "" {
		offer(ch, &agentpb.ContainerLogsResult{CommandId: commandID, Line: failure, IsStderr: true})
	}
	close(ch)
	delete(c.logs, commandID)
	return true
}

// close ends what waits for the worker.
func (c *WorkerConn) close() {
	close(c.done)
	c.mu.Lock()
	defer c.mu.Unlock()
	for id, ch := range c.logs {
		close(ch)
		delete(c.logs, id)
	}
	for id, s := range c.streams {
		s.Abort(errDisconnected)
		delete(c.streams, id)
	}
}

func offer(ch chan *agentpb.ContainerLogsResult, line *agentpb.ContainerLogsResult) {
	select {
	case ch <- line:
	default:
	}
}
