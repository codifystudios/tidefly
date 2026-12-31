package remote

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
)

const (
	methodFollowLogs = "follow_logs"
	methodConsole    = "console"
	methodEvents     = "events"

	chunkSize = 32 << 10
	// What a stream carries that is no message of a console.
	dataKind = runtime.WSBinary
)

// ── Worker ──────────────────────────────────────────────────────────────────

// ServeStream runs a call that goes on until it ends by itself, ctx does, or the
// plane closes the stream.
func (s *Server) ServeStream(ctx context.Context, method string, args []byte, stream *Stream) error {
	var r request
	if err := json.Unmarshal(args, &r); err != nil {
		return fmt.Errorf("decode %s: %w", method, err)
	}
	switch method {
	case methodFollowLogs:
		return s.followLogs(ctx, r, stream)
	case methodConsole:
		// It ends with the stream, which fails ReadMessage. A canceled context
		// would cut the connection before the shell is told to leave.
		return s.rt.ExecAttach(context.WithoutCancel(ctx), r.ID, stream)
	case methodEvents:
		return s.events(ctx, stream)
	default:
		return fmt.Errorf("%s: %w", method, ErrUnsupported)
	}
}

// ReadMessage and WriteMessage make a stream the other end of a console.
func (s *Stream) ReadMessage() (int, []byte, error) { return s.Recv() }

func (s *Stream) WriteMessage(kind int, data []byte) error { return s.Send(kind, data) }

func (s *Server) followLogs(ctx context.Context, r request, stream *Stream) error {
	if r.Logs == nil {
		return fmt.Errorf("follow logs: %w", ErrUnsupported)
	}
	logs, err := s.rt.ContainerLogs(ctx, r.ID, *r.Logs)
	if err != nil {
		return err
	}
	// A read on a quiet container returns only once the reader is closed.
	stop := context.AfterFunc(ctx, func() { _ = logs.Close() })
	defer func() {
		if stop() {
			_ = logs.Close()
		}
	}()
	chunk := make([]byte, chunkSize)
	for {
		n, err := logs.Read(chunk)
		if n > 0 {
			if err := stream.Send(dataKind, append([]byte(nil), chunk[:n]...)); err != nil {
				return err
			}
		}
		if errors.Is(err, io.EOF) || ctx.Err() != nil {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

func (s *Server) events(ctx context.Context, stream *Stream) error {
	events, errs := s.rt.EventStream(ctx)
	for {
		select {
		case <-ctx.Done():
			return nil
		case err := <-errs:
			return err
		case e, ok := <-events:
			if !ok {
				select {
				case err := <-errs:
					return err
				default:
					return nil
				}
			}
			data, err := json.Marshal(e)
			if err != nil {
				return err
			}
			if err := stream.Send(dataKind, data); err != nil {
				return err
			}
		}
	}
}

// ── Plane ───────────────────────────────────────────────────────────────────

// stream opens a call that goes on. It ends with ctx.
func (r *Runtime) stream(ctx context.Context, method string, in request) (*Stream, error) {
	args, err := json.Marshal(in)
	if err != nil {
		return nil, fmt.Errorf("encode %s: %w", method, err)
	}
	s, err := r.caller.Open(ctx, method, args)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", method, err)
	}
	context.AfterFunc(ctx, func() { s.Close(nil) })
	return s, nil
}

// follow reads the log of a stream as it comes.
type follow struct {
	stream *Stream
	rest   []byte
}

func (f *follow) Read(p []byte) (int, error) {
	for len(f.rest) == 0 {
		_, data, err := f.stream.Recv()
		if err != nil {
			return 0, err
		}
		f.rest = data
	}
	n := copy(p, f.rest)
	f.rest = f.rest[n:]
	return n, nil
}

func (f *follow) Close() error {
	f.stream.Close(nil)
	return nil
}

// ExecAttach passes a console through until one side ends it. The caller has to
// let ws.ReadMessage fail afterwards, or one goroutine stays behind.
func (r *Runtime) ExecAttach(ctx context.Context, containerID string, ws runtime.ExecConn) error {
	s, err := r.stream(ctx, methodConsole, request{ID: containerID})
	if err != nil {
		return err
	}
	defer s.Close(nil)
	go func() {
		for {
			kind, data, err := ws.ReadMessage()
			if err != nil || s.Send(kind, data) != nil {
				s.Close(nil)
				return
			}
		}
	}()
	for {
		kind, data, err := s.Recv()
		if errors.Is(err, io.EOF) || errors.Is(err, errStreamClosed) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := ws.WriteMessage(kind, data); err != nil {
			return err
		}
	}
}

// EventStream passes on what happens to the containers of the worker. It ends
// with an error once the connection to the worker does.
func (r *Runtime) EventStream(ctx context.Context) (<-chan runtime.ContainerEvent, <-chan error) {
	out := make(chan runtime.ContainerEvent, window)
	errs := make(chan error, 1)
	go func() {
		defer close(out)
		s, err := r.stream(ctx, methodEvents, request{})
		if err != nil {
			errs <- err
			return
		}
		defer s.Close(nil)
		for {
			_, data, err := s.Recv()
			if err != nil {
				if ctx.Err() == nil {
					errs <- fmt.Errorf("events: %w", err)
				}
				return
			}
			var e runtime.ContainerEvent
			if err := json.Unmarshal(data, &e); err != nil {
				errs <- fmt.Errorf("decode event: %w", err)
				return
			}
			select {
			case out <- e:
			case <-ctx.Done():
				return
			}
		}
	}()
	return out, errs
}
