package agent

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/codifystudios/tidefly/internal/agent/update"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime/remote"
	agentpb "github.com/codifystudios/tidefly/internal/proto"
)

type CommandHandler struct {
	stream agentpb.AgentService_ConnectClient
	rt     *RuntimeClient

	// accepted is told that the plane took the connection, update replaces the
	// agent.
	accepted func()
	update   update.Updater

	// runtime answers the calls of the plane.
	runtime *remote.Server

	// What the plane may still give up, by command ID.
	mu      sync.Mutex
	running map[string]context.CancelFunc
	streams map[string]*remote.Stream
}

func NewCommandHandler(stream agentpb.AgentService_ConnectClient, rt *RuntimeClient) *CommandHandler {
	return &CommandHandler{
		stream:  stream,
		rt:      rt,
		runtime: remote.NewServer(rt.rt),
		running: map[string]context.CancelFunc{},
		streams: map[string]*remote.Stream{},
	}
}

// Close gives up what belongs to the connection.
func (h *CommandHandler) Close() {
	h.mu.Lock()
	for _, cancel := range h.running {
		cancel()
	}
	for _, s := range h.streams {
		s.Abort(context.Canceled)
	}
	h.mu.Unlock()
	h.runtime.Close()
}

func (h *CommandHandler) Handle(ctx context.Context, msg *agentpb.PlaneMessage) error {
	slog.Debug("agent: received command", "command_id", msg.CommandId, "type", fmt.Sprintf("%T", msg.Payload))
	switch p := msg.Payload.(type) {
	case *agentpb.PlaneMessage_Ack:
		if !p.Ack.Accepted {
			return fmt.Errorf("plane rejected connection: %s", p.Ack.Reason)
		}
		slog.Info("agent: connection accepted by plane")
		if h.accepted != nil {
			h.accepted()
		}

	case *agentpb.PlaneMessage_Runtime:
		if p.Runtime.Method == remote.MethodCancel {
			h.cancel(string(p.Runtime.Args))
			return nil
		}
		// A pull or a stop must not hold up the next command.
		h.start(ctx, msg.CommandId, func(ctx context.Context) {
			h.handleRuntime(ctx, msg.CommandId, p.Runtime)
		})

	case *agentpb.PlaneMessage_Stream:
		h.handleStream(ctx, p.Stream)

	case *agentpb.PlaneMessage_StreamLogs:
		h.start(ctx, msg.CommandId, func(ctx context.Context) {
			h.handleStreamLogs(ctx, msg.CommandId, p.StreamLogs)
		})

	default:
		slog.Warn("agent: unknown command type", "type", fmt.Sprintf("%T", msg.Payload))
	}
	return nil
}

// start runs a command beside the others. It notes the command before the next
// one is read, which may be the one giving it up.
func (h *CommandHandler) start(ctx context.Context, cmdID string, run func(context.Context)) {
	h.mu.Lock()
	defer h.mu.Unlock()
	ctx, cancel := context.WithCancel(ctx)
	h.running[cmdID] = cancel
	go func() {
		defer func() {
			h.mu.Lock()
			delete(h.running, cmdID)
			h.mu.Unlock()
			cancel()
		}()
		run(ctx)
	}()
}

func (h *CommandHandler) cancel(cmdID string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if cancel, ok := h.running[cmdID]; ok {
		cancel()
	}
}

func (h *CommandHandler) handleRuntime(ctx context.Context, cmdID string, cmd *agentpb.CmdRuntime) {
	result := &agentpb.RuntimeResult{CommandId: cmdID}
	var answer []byte
	var err error
	if cmd.Method == remote.MethodUpdateAgent && h.update != nil {
		var version string
		if version, err = remote.UpdateVersion(cmd.Args); err == nil {
			err = h.update(ctx, version)
		}
	} else {
		answer, err = h.runtime.Serve(ctx, cmd.Method, cmd.Args)
	}
	if err != nil {
		result.Error, result.ErrorKind = err.Error(), remote.Kind(err)
	} else {
		result.Result = answer
	}
	h.send(&agentpb.AgentMessage_RuntimeResult{RuntimeResult: result})
}

// handleStreamLogs sends the lines of a container and says when there are no
// more.
func (h *CommandHandler) handleStreamLogs(ctx context.Context, cmdID string, cmd *agentpb.CmdStreamLogs) {
	lines, err := h.rt.StreamLogs(ctx, cmd.ContainerId, cmd.Follow, cmd.TailLines)
	if err != nil {
		h.send(&agentpb.AgentMessage_Error{Error: &agentpb.ErrorEvent{
			CommandId: cmdID, Code: "LOGS_FAILED", Message: err.Error(),
		}})
		return
	}
	for line := range lines {
		h.send(&agentpb.AgentMessage_ContainerLogs{ContainerLogs: &agentpb.ContainerLogsResult{
			CommandId:   cmdID,
			ContainerId: cmd.ContainerId,
			Line:        line.Text,
			IsStderr:    line.IsStderr,
			Timestamp:   time.Now().UnixMilli(),
		}})
	}
	h.send(&agentpb.AgentMessage_CommandAck{CommandAck: &agentpb.CommandAck{CommandId: cmdID, Accepted: true}})
}

// send puts the payload into a message. A broken connection shows up when the
// next command is read, so it is only noted here.
func (h *CommandHandler) send(payload any) {
	if err := h.sendErr(payload); err != nil {
		slog.Warn("agent: message not sent", "type", fmt.Sprintf("%T", payload), "error", err)
	}
}

func (h *CommandHandler) sendErr(payload any) error {
	msg := &agentpb.AgentMessage{MessageId: uuid.New().String()}
	switch p := payload.(type) {
	case *agentpb.AgentMessage_RuntimeResult:
		msg.Payload = p
	case *agentpb.AgentMessage_ContainerLogs:
		msg.Payload = p
	case *agentpb.AgentMessage_CommandAck:
		msg.Payload = p
	case *agentpb.AgentMessage_Error:
		msg.Payload = p
	case *agentpb.AgentMessage_Stream:
		msg.Payload = p
	}
	return h.stream.Send(msg)
}
