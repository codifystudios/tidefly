package agent

import (
	"context"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime/remote"
	agentpb "github.com/codifystudios/tidefly/internal/proto"
)

// handleStream opens a stream or hands a frame to an open one. It does not
// block.
func (h *CommandHandler) handleStream(ctx context.Context, f *agentpb.StreamFrame) {
	id := f.StreamId
	h.mu.Lock()
	s := h.streams[id]
	if s == nil && f.Method != "" {
		s = remote.NewStream(id, func(f *agentpb.StreamFrame) error {
			return h.sendErr(&agentpb.AgentMessage_Stream{Stream: f})
		})
		h.streams[id] = s
		h.mu.Unlock()
		h.start(ctx, id, func(ctx context.Context) { h.serve(ctx, s, f) })
		return
	}
	h.mu.Unlock()
	if s != nil {
		s.Deliver(f)
	}
}

func (h *CommandHandler) serve(ctx context.Context, s *remote.Stream, open *agentpb.StreamFrame) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() {
		select {
		case <-s.Done():
			cancel()
		case <-ctx.Done():
		}
	}()
	err := s.Ready()
	if err == nil {
		err = h.runtime.ServeStream(ctx, open.Method, open.Args, s)
	}
	s.Close(err)
	h.mu.Lock()
	delete(h.streams, open.StreamId)
	h.mu.Unlock()
}
