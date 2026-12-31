package converter

import (
	"archive/tar"
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/manifest"
	gogit "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	gogithttp "github.com/go-git/go-git/v5/plumbing/transport/http"
)

// BuildGitContext clones a repo and returns a tar buffer for BuildImageFromContext.
// Used by the ServiceManager when it needs to rebuild without re-running Convert.
func BuildGitContext(gitURL, branch, token, dockerfile string) (*bytes.Buffer, error) {
	dir, cleanup, err := clone(gitURL, branch, token)
	if err != nil {
		return nil, err
	}
	defer cleanup()
	return PackContext(dir, dockerfile, runtime.MaxContextBytes)
}

// clone checks out one branch into a directory that cleanup removes.
func clone(gitURL, branch, token string) (dir string, cleanup func(), err error) {
	if branch == "" {
		branch = "main"
	}
	if err := manifest.CheckGitURL(gitURL); err != nil {
		return "", nil, err
	}
	// The image of the plane has no temporary directory of its own.
	if err := os.MkdirAll(os.TempDir(), 0o1777); err != nil {
		return "", nil, fmt.Errorf("ensure temp dir: %w", err)
	}
	dir, err = os.MkdirTemp("", "tidefly-git-*")
	if err != nil {
		return "", nil, fmt.Errorf("create temp dir: %w", err)
	}
	cleanup = func() { _ = os.RemoveAll(dir) }

	options := &gogit.CloneOptions{
		URL:           gitURL,
		ReferenceName: plumbing.NewBranchReferenceName(branch),
		SingleBranch:  true,
		Depth:         1,
	}
	if token != "" {
		options.Auth = &gogithttp.BasicAuth{Username: "x-token", Password: token}
	}
	if _, err := gogit.PlainClone(dir, false, options); err != nil {
		cleanup()
		return "", nil, fmt.Errorf("clone %q: %w", gitURL, err)
	}
	return dir, cleanup, nil
}

// PackContext turns a checkout into a build context. A repository must not
// reach files outside of itself, neither here nor on the server that builds.
func PackContext(dir, dockerfile string, limit int) (*bytes.Buffer, error) {
	if err := checkInside(dir, dockerfile, ".dockerignore", ".containerignore"); err != nil {
		return nil, err
	}

	buf := new(bytes.Buffer)
	tw := tar.NewWriter(&limited{buf: buf, limit: limit})
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if entry.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		return pack(tw, path, rel)
	})
	if err != nil {
		return nil, err
	}
	return buf, tw.Close()
}

// pack writes a file or a link, anything else is left out.
func pack(tw *tar.Writer, path, name string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	header := &tar.Header{
		Name:    filepath.ToSlash(name),
		Mode:    int64(info.Mode().Perm()),
		ModTime: info.ModTime(),
	}
	switch {
	case info.Mode()&fs.ModeSymlink != 0:
		header.Typeflag = tar.TypeSymlink
		if header.Linkname, err = os.Readlink(path); err != nil {
			return err
		}
		return tw.WriteHeader(header)
	case !info.Mode().IsRegular():
		return nil
	}

	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	header.Typeflag, header.Size = tar.TypeReg, info.Size()
	if err := tw.WriteHeader(header); err != nil {
		return err
	}
	_, err = io.Copy(tw, f)
	return err
}

// checkInside rejects names that lead out of dir. Names that are not there pass.
func checkInside(dir string, names ...string) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	for _, name := range names {
		if name == "" {
			continue
		}
		if _, err := root.Stat(name); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("%w: %s does not stay inside the repository: %v", manifest.ErrInvalidManifest, name, err)
		}
	}
	return nil
}

// limited is a buffer that fails once it is full.
type limited struct {
	buf   *bytes.Buffer
	limit int
}

func (l *limited) Write(p []byte) (int, error) {
	if l.buf.Len()+len(p) > l.limit {
		return 0, fmt.Errorf("%w: the build context is larger than %d MiB", manifest.ErrInvalidManifest, l.limit>>20)
	}
	return l.buf.Write(p)
}
