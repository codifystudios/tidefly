package logmon_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/logmon"
	"github.com/codifystudios/tidefly/internal/plane/notification"
	"github.com/codifystudios/tidefly/internal/plane/platform/config"
	"github.com/codifystudios/tidefly/internal/plane/platform/eventbus"
	"github.com/codifystudios/tidefly/internal/plane/platform/logger"
	"github.com/codifystudios/tidefly/tests/testkit"
)

// logged has a crashed container of Tidefly and one it did not make.
type logged struct {
	runtime.Runtime
	lines map[string][]string
}

func (l logged) ListContainers(context.Context, bool) ([]runtime.Container, error) {
	owned := map[string]string{runtime.LabelServiceID: "s1"}
	return []runtime.Container{
		{ID: "ours", Name: "db", Status: runtime.StatusExited, Labels: owned},
		{ID: "theirs", Name: "other", Status: runtime.StatusExited},
	}, nil
}

func (l logged) ContainerLogs(_ context.Context, id string, _ runtime.LogOptions) (io.ReadCloser, error) {
	var out bytes.Buffer
	for _, line := range l.lines[id] {
		header := [8]byte{1}
		binary.BigEndian.PutUint32(header[4:], uint32(len(line)+1))
		out.Write(header[:])
		out.WriteString(line + "\n")
	}
	return io.NopCloser(&out), nil
}

func TestWhatALogReports(t *testing.T) {
	db := testkit.Start(t).DB
	log, err := logger.New(false, nil)
	if err != nil {
		t.Fatal(err)
	}
	rt := logged{lines: map[string][]string{
		"ours": {
			"2027-01-02T10:00:00Z ready to accept connections",
			"2027-01-02T10:00:01Z connection error: refused",
			"2027-01-02T10:00:02Z connection error: refused",
			"",
			"error_log = /var/log/x",
			"write: broken pipe error",
			"warning: this option is deprecated",
			"panic: out of memory",
			"[error] deprecated option, cannot start",
			"ERROR: failed " + strings.Repeat("x", 300),
			"Error: in 18+, these images are configured differently",
			"!",
			"see https://example.com/error",
			"the volume is at the old path",
			"move the data first",
			"and start again",
		},
		"theirs": {"error: not our business"},
	}}
	notifications := notification.New(db, eventbus.New())
	w := logmon.New(rt, log, config.LogWatcherConfig{
		PollInterval: time.Hour, TailLines: "50", MaxMessageLen: 100, DedupWindow: time.Minute,
	}, notifications, notification.NewNotifier(db, log))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go w.Run(ctx)

	var got []string
	deadline := time.Now().Add(10 * time.Second)
	for len(got) < 5 {
		if time.Now().After(deadline) {
			t.Fatalf("notifications: %q", got)
		}
		time.Sleep(100 * time.Millisecond)
		list, err := notifications.List(ctx)
		if err != nil {
			t.Fatal(err)
		}
		got = got[:0]
		for _, n := range list {
			got = append(got, n.ContainerName+" "+string(n.Severity)+" "+n.Message)
		}
	}
	slices.Sort(got)
	want := []string{
		"db ERROR ERROR: failed " + strings.Repeat("x", 86) + " …",
		"db ERROR [error] deprecated option, cannot start",
		"db ERROR connection error: refused",
		"db FATAL panic: out of memory",
		"db WARN PostgreSQL upgrade required: run pg_upgrade or use a fresh volume — " +
			"the volume is at the old path | move the data first | and start again",
	}
	if !slices.Equal(got, want) {
		t.Errorf("notifications:\n%q\nwant:\n%q", got, want)
	}
}
