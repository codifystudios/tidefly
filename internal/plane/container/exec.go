package container

import (
	"context"
	"io"
	"net/http"
	"sync"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/olahol/melody"
)

// melodyConn bridges a melody.Session to runtime.ExecConn.
type melodyConn struct {
	s      *melody.Session
	readCh chan melodyMsg
	closed chan struct{}
	close  func()
}

type melodyMsg struct {
	msgType int
	data    []byte
}

func newMelodyConn(s *melody.Session) *melodyConn {
	closed := make(chan struct{})
	return &melodyConn{
		s: s, readCh: make(chan melodyMsg, 64), closed: closed,
		close: sync.OnceFunc(func() { close(closed) }),
	}
}

func (m *melodyConn) feed(msgType int, data []byte) {
	select {
	case m.readCh <- melodyMsg{msgType: msgType, data: data}:
	case <-m.closed:
	}
}

func (m *melodyConn) ReadMessage() (int, []byte, error) {
	select {
	case msg := <-m.readCh:
		return msg.msgType, msg.data, nil
	case <-m.closed:
		// Without this a console would stay open for good.
		return 0, nil, io.EOF
	}
}

func (m *melodyConn) WriteMessage(msgType int, data []byte) error {
	if msgType == runtime.WSBinary {
		return m.s.WriteBinary(data)
	}
	return m.s.Write(data)
}

var execSessions sync.Map // *melody.Session → *melodyConn

func (h *Handler) setupExecHandlers() {
	h.execMel.HandleConnect(func(s *melody.Session) {
		t := targetOf(s.Request)
		mc := newMelodyConn(s)
		execSessions.Store(s, mc)
		go func() {
			// Closing the session ends the console. The request is canceled then
			// too, which would cut off Podman before the shell is told to leave.
			ctx := context.WithoutCancel(s.Request.Context())
			if err := t.rt.ExecAttach(ctx, t.ID, mc); err != nil {
				h.log.Info("exec", "attach ended: "+err.Error())
			}
			execSessions.Delete(s)
			_ = s.Close()
		}()
	})
	h.execMel.HandleMessage(func(s *melody.Session, msg []byte) {
		if v, ok := execSessions.Load(s); ok {
			v.(*melodyConn).feed(runtime.WSText, msg)
		}
	})
	h.execMel.HandleMessageBinary(func(s *melody.Session, msg []byte) {
		if v, ok := execSessions.Load(s); ok {
			v.(*melodyConn).feed(runtime.WSBinary, msg)
		}
	})
	h.execMel.HandleDisconnect(func(s *melody.Session) {
		if v, ok := execSessions.LoadAndDelete(s); ok {
			v.(*melodyConn).close()
		}
	})
	h.execMel.HandleError(func(s *melody.Session, err error) {
		// Normal client disconnect — not an error
		h.log.Info("exec", "client disconnected: "+err.Error())
	})
}

func (h *Handler) Exec(w http.ResponseWriter, r *http.Request) {
	if err := h.execMel.HandleRequest(w, r); err != nil {
		h.log.Errorw("containers", "exec websocket upgrade failed", "error", err)
	}
}
