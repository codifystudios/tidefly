package runtime_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime/remote"
)

// builder keeps what it is given to build.
type builder struct {
	runtime.Runtime
	got  []byte
	fail error
}

func (b *builder) BuildImageFromContext(
	_ context.Context, _ string, _ runtime.BuildOptions, buildContext io.Reader,
) error {
	got, err := io.ReadAll(buildContext)
	if err != nil {
		return err
	}
	b.got = got
	return b.fail
}

func build(t *testing.T, server *remote.Server, content []byte) error {
	t.Helper()
	rt := remote.New(loopback{server}, runtime.RuntimeDocker)
	err := rt.BuildImageFromContext(t.Context(), "tag", runtime.BuildOptions{}, bytes.NewReader(content))
	if n := server.Uploads(); n != 0 {
		t.Errorf("%d uploads are left", n)
	}
	return err
}

func TestContextArrivesAsItWasSent(t *testing.T) {
	for _, size := range []int{1, 1 << 20, 5<<20 + 7} {
		b := &builder{}
		content := bytes.Repeat([]byte{0, 1, 2, 255}, size/4+1)[:size]
		if err := build(t, remote.NewServer(b), content); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(b.got, content) {
			t.Errorf("%d bytes arrived as %d", size, len(b.got))
		}
	}
}

func TestUploadsAreDropped(t *testing.T) {
	if err := build(t, remote.NewServer(&builder{fail: errors.New("step failed")}), []byte("x")); err == nil {
		t.Error("a failed build passes")
	}

	small := remote.NewServer(&builder{})
	small.Limit(2 << 20)
	err := build(t, small, make([]byte, 3<<20))
	if err == nil || !strings.Contains(err.Error(), "larger than 2 MiB") {
		t.Errorf("over the limit: %v", err)
	}
}

func call(t *testing.T, server *remote.Server, method string, args map[string]any) error {
	t.Helper()
	raw, err := json.Marshal(args)
	if err != nil {
		t.Fatal(err)
	}
	_, err = server.Serve(t.Context(), method, raw)
	return err
}

func TestUploadTakesChunksInOrder(t *testing.T) {
	server := remote.NewServer(&builder{})
	chunk := map[string]any{"id": "a", "data": []byte("abc")}
	if err := call(t, server, "UploadContext", chunk); err != nil {
		t.Fatal(err)
	}
	if err := call(t, server, "UploadContext", chunk); err == nil {
		t.Error("the same chunk is taken twice")
	}
	if err := call(t, server, "UploadContext", map[string]any{"id": "b", "offset": 3}); err == nil {
		t.Error("an upload starts in the middle")
	}
	if err := call(t, server, "BuildUpload", map[string]any{"id": "b"}); err == nil {
		t.Error("builds without an upload")
	}

	// A lost connection leaves nothing behind, and nothing arrives late.
	server.Close()
	if n := server.Uploads(); n != 0 {
		t.Errorf("%d uploads are left", n)
	}
	if err := call(t, server, "UploadContext", map[string]any{"id": "c"}); err == nil {
		t.Error("a closed server takes uploads")
	}
}

// The limit and a lost connection both drop an upload, at the same time too.
func TestCloseWhileOverTheLimit(t *testing.T) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		for range 2000 {
			server := remote.NewServer(&builder{})
			server.Limit(1)
			added := make(chan struct{})
			go func() {
				defer close(added)
				_, _ = server.Serve(context.Background(), "UploadContext", []byte(`{"id":"a","data":"YWI="}`))
			}()
			server.Close()
			<-added
		}
	}()
	select {
	case <-done:
	case <-time.After(time.Minute):
		t.Fatal("close and an upload over the limit wait for each other")
	}
}
