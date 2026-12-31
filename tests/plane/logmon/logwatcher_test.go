package logmon_test

import (
	"context"
	"errors"
	"io"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/logmon"
	"github.com/codifystudios/tidefly/internal/plane/platform/config"
	"github.com/codifystudios/tidefly/internal/plane/platform/logger"
)

// dropping has one running container whose log stream ends at once, as when the
// connection to a worker drops.
type dropping struct {
	runtime.Runtime
	opened chan runtime.LogOptions
	calls  *atomic.Int32
}

func (dropping) ListContainers(context.Context, bool) ([]runtime.Container, error) {
	return []runtime.Container{{
		ID: "c1", Name: "vt", Status: runtime.StatusRunning, Labels: map[string]string{runtime.LabelServiceID: "s1"},
	}}, nil
}

func (d dropping) ContainerLogs(ctx context.Context, _ string, opts runtime.LogOptions) (io.ReadCloser, error) {
	select {
	case d.opened <- opts:
	case <-ctx.Done():
	}
	if d.calls.Add(1) == 1 {
		return nil, errors.New("not reachable")
	}
	return io.NopCloser(strings.NewReader("")), nil
}

func TestLostLogStreamIsOpenedAgain(t *testing.T) {
	log, err := logger.New(false, nil)
	if err != nil {
		t.Fatal(err)
	}
	rt := dropping{opened: make(chan runtime.LogOptions), calls: new(atomic.Int32)}
	w := logmon.New(rt, log, config.LogWatcherConfig{PollInterval: 10 * time.Millisecond, TailLines: "50"}, nil, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go w.Run(ctx)

	for i := range 3 {
		select {
		case opts := <-rt.opened:
			// The first stream fails, so nothing was read before the third.
			if (opts.Since == "") != (i < 2) || !opts.Follow {
				t.Errorf("stream %d: %+v", i+1, opts)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("stream %d was not opened", i+1)
		}
	}
}
