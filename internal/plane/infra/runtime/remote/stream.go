package remote

import (
	"errors"
	"io"
	"sync"

	agentpb "github.com/codifystudios/tidefly/internal/proto"
)

// window is how many frames with data one side may send ahead of the other. It
// keeps a slow reader from filling the memory, or holding up the connection that
// everything else of the worker shares.
const window = 32

var (
	errStreamClosed = errors.New("stream closed")
	errOverflow     = errors.New("stream: more data than there was room for")
)

// Stream is one end of a call that goes on.
type Stream struct {
	id   string
	send func(*agentpb.StreamFrame) error

	in     chan *agentpb.StreamFrame
	credit chan struct{}
	opened chan struct{}
	done   chan struct{}

	open, end sync.Once
	cause     error
}

// NewStream returns an end that sends its frames with send.
func NewStream(id string, send func(*agentpb.StreamFrame) error) *Stream {
	return &Stream{
		id: id, send: send,
		in:     make(chan *agentpb.StreamFrame, window),
		credit: make(chan struct{}, window),
		opened: make(chan struct{}),
		done:   make(chan struct{}),
	}
}

// Ready tells the other end that this one takes data.
func (s *Stream) Ready() error {
	return s.send(&agentpb.StreamFrame{StreamId: s.id, Credit: window})
}

// Opened closes once the other end takes data.
func (s *Stream) Opened() <-chan struct{} { return s.opened }

// Done closes when the stream is over, Err says why.
func (s *Stream) Done() <-chan struct{} { return s.done }

// Err is io.EOF for a stream that ended in order, and only valid once Done.
func (s *Stream) Err() error { return s.cause }

// Deliver takes a frame of the other end. It never blocks.
func (s *Stream) Deliver(f *agentpb.StreamFrame) {
	for range min(f.Credit, window) {
		select {
		case s.credit <- struct{}{}:
		default:
		}
	}
	if f.Credit > 0 {
		s.open.Do(func() { close(s.opened) })
	}
	if f.Kind != 0 {
		select {
		case s.in <- f:
		default:
			s.Close(errOverflow)
		}
	}
	if f.End {
		cause := io.EOF
		if f.Error != "" {
			cause = &Error{Message: f.Error, Kind: f.ErrorKind}
		}
		s.Abort(cause)
	}
}

// Send passes data on, as soon as the other end has room for it.
func (s *Stream) Send(kind int, data []byte) error {
	select {
	case <-s.done:
		return s.cause
	default:
	}
	select {
	case <-s.credit:
	case <-s.done:
		return s.cause
	}
	return s.send(&agentpb.StreamFrame{StreamId: s.id, Kind: int32(kind), Data: data})
}

// Recv returns the next data of the other end.
func (s *Stream) Recv() (int, []byte, error) {
	var f *agentpb.StreamFrame
	select {
	case f = <-s.in:
	case <-s.done:
		// What came before the end still counts.
		select {
		case f = <-s.in:
		default:
			return 0, nil, s.cause
		}
	}
	// A lost connection shows up as the end of the stream.
	_ = s.send(&agentpb.StreamFrame{StreamId: s.id, Credit: 1})
	return int(f.Kind), f.Data, nil
}

// Close ends the stream and tells the other end, with the failure if there was
// one.
func (s *Stream) Close(failure error) {
	f := &agentpb.StreamFrame{StreamId: s.id, End: true}
	cause := errStreamClosed
	if failure != nil {
		f.Error, f.ErrorKind, cause = failure.Error(), Kind(failure), failure
	}
	if s.Abort(cause) {
		_ = s.send(f)
	}
}

// Abort ends the stream on this end only. It reports whether it was still open.
func (s *Stream) Abort(cause error) (ended bool) {
	s.end.Do(func() {
		s.cause, ended = cause, true
		close(s.done)
	})
	return ended
}
