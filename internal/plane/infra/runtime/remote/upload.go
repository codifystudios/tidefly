package remote

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"sync"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
)

// A call takes 4 MiB and JSON makes bytes a third longer.
const chunkBytes = 1 << 20

var (
	errNoUpload = errors.New("the build context is not there")
	errClosed   = errors.New("the connection to the plane is gone")
)

// Server answers the calls of one connection to the plane. It holds the build
// contexts that are on their way.
type Server struct {
	rt    runtime.Runtime
	limit int64

	mu      sync.Mutex
	uploads map[string]*upload
	closed  bool
}

// upload is a file without a name, so that nothing is left behind.
type upload struct {
	mu   sync.Mutex
	file *os.File
	size int64
}

func NewServer(rt runtime.Runtime) *Server {
	return &Server{rt: rt, limit: runtime.MaxContextBytes, uploads: map[string]*upload{}}
}

// Limit changes the size a build context may have.
func (s *Server) Limit(bytes int64) { s.limit = bytes }

// Uploads counts the build contexts the server holds.
func (s *Server) Uploads() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.uploads)
}

// Close drops what was uploaded and takes no more.
func (s *Server) Close() {
	s.mu.Lock()
	s.closed = true
	uploads := s.uploads
	s.uploads = map[string]*upload{}
	s.mu.Unlock()
	// Closing waits for a chunk that is written, which may want s.mu.
	for _, u := range uploads {
		u.close()
	}
}

// add appends a chunk, the first one at offset 0 starts the upload.
func (s *Server) add(id string, offset int64, data []byte) error {
	u, err := s.open(id, offset)
	if err != nil {
		return err
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	if offset != u.size {
		return fmt.Errorf("build context: chunk at %d, expected %d", offset, u.size)
	}
	if u.size+int64(len(data)) > s.limit {
		s.discard(id)
		return fmt.Errorf("the build context is larger than %d MiB", s.limit>>20)
	}
	n, err := u.file.Write(data)
	u.size += int64(n)
	if err != nil {
		return fmt.Errorf("store build context: %w", err)
	}
	return nil
}

func (s *Server) open(id string, offset int64) (*upload, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil, errClosed
	}
	if u, ok := s.uploads[id]; ok {
		return u, nil
	}
	if offset != 0 {
		return nil, errNoUpload
	}
	file, err := anonymousFile()
	if err != nil {
		return nil, fmt.Errorf("store build context: %w", err)
	}
	u := &upload{file: file}
	s.uploads[id] = u
	return u, nil
}

// anonymousFile is gone as soon as it is closed. The image of the agent has no
// temporary directory of its own.
func anonymousFile() (*os.File, error) {
	if err := os.MkdirAll(os.TempDir(), 0o1777); err != nil {
		return nil, err
	}
	file, err := os.CreateTemp("", "tidefly-context-*")
	if err != nil {
		return nil, err
	}
	if err := os.Remove(file.Name()); err != nil {
		_ = file.Close()
		return nil, err
	}
	return file, nil
}

// take removes an upload from the server, the caller closes it.
func (s *Server) take(id string) (*upload, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.uploads[id]
	delete(s.uploads, id)
	return u, ok
}

func (s *Server) discard(id string) {
	if u, ok := s.take(id); ok {
		_ = u.file.Close()
	}
}

func (u *upload) close() {
	u.mu.Lock()
	defer u.mu.Unlock()
	_ = u.file.Close()
}

// build builds from an upload, which is gone afterwards.
func (s *Server) build(ctx context.Context, id, tag string, opts runtime.BuildOptions) error {
	u, ok := s.take(id)
	if !ok {
		return errNoUpload
	}
	defer u.close()
	if _, err := u.file.Seek(0, io.SeekStart); err != nil {
		return fmt.Errorf("read build context: %w", err)
	}
	return s.rt.BuildImageFromContext(ctx, tag, opts, u.file)
}
