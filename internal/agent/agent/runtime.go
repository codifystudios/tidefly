package agent

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime/docker"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime/podman"
)

type LogLine struct {
	Text     string
	IsStderr bool
}

// RuntimeClient is the runtime of the worker.
type RuntimeClient struct {
	rt runtime.Runtime
}

// NewRuntimeClient connects to the runtime. An empty socket means the usual one.
func NewRuntimeClient(runtimeType, socketPath string) (*RuntimeClient, error) {
	var (
		rt  runtime.Runtime
		err error
	)
	switch runtime.RuntimeType(runtimeType) {
	case runtime.RuntimeDocker:
		rt, err = docker.New(socketPath, nil)
	case runtime.RuntimePodman:
		rt, err = podman.New(socketPath, nil)
	default:
		return nil, fmt.Errorf("unknown runtime %q: use docker or podman", runtimeType)
	}
	if err != nil {
		return nil, err
	}
	return &RuntimeClient{rt: rt}, nil
}

func (r *RuntimeClient) warnAboutLimits(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if info, err := r.rt.SystemInfo(ctx); err == nil && len(info.MissingLimits) > 0 {
		slog.Warn("agent: " + runtime.LimitsWarning(info.MissingLimits))
	}
}

// StreamLogs returns the lines of a container. The channel closes after the last
// one, or once ctx ends.
func (r *RuntimeClient) StreamLogs(
	ctx context.Context,
	containerID string,
	follow bool,
	tailLines int32,
) (<-chan LogLine, error) {
	tail := "50"
	if tailLines > 0 {
		tail = strconv.Itoa(int(tailLines))
	}
	reader, err := r.rt.ContainerLogs(ctx, containerID, runtime.LogOptions{Follow: follow, Tail: tail})
	if err != nil {
		return nil, err
	}
	ch := make(chan LogLine, 100)
	go func() {
		defer close(ch)
		defer func() { _ = reader.Close() }()
		// Every line comes with 8 bytes of header: the stream and the length.
		header := make([]byte, 8)
		for {
			if _, err := io.ReadFull(reader, header); err != nil {
				return
			}
			payload := make([]byte, binary.BigEndian.Uint32(header[4:]))
			if _, err := io.ReadFull(reader, payload); err != nil {
				return
			}
			select {
			case ch <- LogLine{Text: strings.TrimRight(string(payload), "\n"), IsStderr: header[0] == 2}:
			case <-ctx.Done():
				return
			}
		}
	}()
	return ch, nil
}
