package agent

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime/remote"
	agentpb "github.com/codifystudios/tidefly/internal/proto"
)

// An agent from before streams answers nothing at all.
const openTimeout = 10 * time.Second

var errDisconnected = errors.New("worker disconnected")

// open starts a stream and waits for the worker to take it.
func (c *WorkerConn) open(ctx context.Context, workerID, method string, args []byte) (*remote.Stream, error) {
	id := cmdID()
	send := func(f *agentpb.StreamFrame) error {
		return c.SendNoWait(&agentpb.PlaneMessage{
			CommandId: id,
			WorkerId:  workerID,
			Payload:   &agentpb.PlaneMessage_Stream{Stream: f},
		})
	}
	s := remote.NewStream(id, send)

	c.mu.Lock()
	select {
	case <-c.done:
		c.mu.Unlock()
		return nil, errDisconnected
	default:
	}
	c.streams[id] = s
	c.mu.Unlock()
	go func() {
		<-s.Done()
		c.mu.Lock()
		delete(c.streams, id)
		c.mu.Unlock()
	}()

	// The first frame opens the stream and gives the worker room to answer.
	first := &agentpb.StreamFrame{StreamId: id, Method: method, Args: args}
	err := send(first)
	if err == nil {
		err = s.Ready()
	}
	if err != nil {
		s.Abort(err)
		return nil, fmt.Errorf("open stream: %w", err)
	}
	timer := time.NewTimer(openTimeout)
	defer timer.Stop()
	select {
	case <-s.Opened():
		return s, nil
	case <-s.Done():
		// A stream that failed at once was open all the same.
		select {
		case <-s.Opened():
			return s, nil
		default:
			return nil, s.Err()
		}
	case <-ctx.Done():
		s.Close(nil)
		return nil, ctx.Err()
	case <-timer.C:
		s.Close(nil)
		return nil, errors.New("the worker did not answer, its agent may need an update")
	}
}

// deliver hands a frame to its stream. Frames of a finished one are dropped.
func (c *WorkerConn) deliver(f *agentpb.StreamFrame) {
	c.mu.Lock()
	s := c.streams[f.StreamId]
	c.mu.Unlock()
	if s != nil {
		s.Deliver(f)
	}
}
