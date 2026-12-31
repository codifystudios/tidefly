package agent

import (
	"context"
	"fmt"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime/remote"
	agentpb "github.com/codifystudios/tidefly/internal/proto"
)

// Runtime is the runtime of a worker. Its calls fail while the worker is not
// connected.
func (c *Client) Runtime(workerID string, kind runtime.RuntimeType) runtime.Runtime {
	return remote.New(&caller{client: c, workerID: workerID}, kind)
}

type caller struct {
	client   *Client
	workerID string
}

func (c *caller) Open(ctx context.Context, method string, args []byte) (*remote.Stream, error) {
	conn, err := c.client.conn(c.workerID)
	if err != nil {
		return nil, err
	}
	return conn.open(ctx, c.workerID, method, args)
}

func (c *caller) Call(ctx context.Context, method string, args []byte) ([]byte, error) {
	conn, err := c.client.conn(c.workerID)
	if err != nil {
		return nil, err
	}
	id := cmdID()
	answer, err := conn.await(ctx, &agentpb.PlaneMessage{
		CommandId: id,
		WorkerId:  c.workerID,
		Payload:   &agentpb.PlaneMessage_Runtime{Runtime: &agentpb.CmdRuntime{Method: method, Args: args}},
	})
	if err != nil {
		if ctx.Err() != nil {
			c.client.cancel(conn, c.workerID, id)
		}
		return nil, err
	}
	result, ok := answer.(*agentpb.RuntimeResult)
	if !ok {
		return nil, fmt.Errorf("unexpected result type %T", answer)
	}
	if result.Error != "" {
		return nil, &remote.Error{Message: result.Error, Kind: result.ErrorKind}
	}
	return result.Result, nil
}
