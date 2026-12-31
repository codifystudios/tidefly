package converter_test

import (
	"context"
	"errors"
	"net/http/cgi"
	"net/http/httptest"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	gogit "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"

	"github.com/codifystudios/tidefly/internal/plane/converter"
	"github.com/codifystudios/tidefly/internal/plane/manifest"
)

// repository serves a Git repository with the files on main and returns its
// address.
func repository(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	repo, err := gogit.PlainInitWithOptions(dir, &gogit.PlainInitOptions{
		InitOptions: gogit.InitOptions{DefaultBranch: plumbing.NewBranchReferenceName("main")},
	})
	if err != nil {
		t.Fatal(err)
	}
	tree, err := repo.Worktree()
	if err != nil {
		t.Fatal(err)
	}
	for name, content := range files {
		write(t, filepath.Join(dir, name), content)
		if _, err := tree.Add(name); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := tree.Commit("init", &gogit.CommitOptions{Author: &object.Signature{Name: "t"}}); err != nil {
		t.Fatal(err)
	}
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git is not installed")
	}
	srv := httptest.NewServer(&cgi.Handler{
		Path: git, Args: []string{"http-backend"},
		Env: []string{"GIT_PROJECT_ROOT=" + dir, "GIT_HTTP_EXPORT_ALL=1"},
	})
	t.Cleanup(srv.Close)
	return srv.URL + "/.git"
}

func TestVariablesReachTheService(t *testing.T) {
	env := []manifest.EnvVar{{Name: "A", Value: "1"}, {Name: "B", Secret: "b"}}
	for source, in := range map[string]converter.ConvertInput{
		"image":      {Image: "nginx"},
		"dockerfile": {Dockerfile: "FROM nginx", Name: "web"},
		"git":        {GitURL: repository(t, map[string]string{"Dockerfile": "FROM nginx"}), Name: "web"},
	} {
		in.Env = env
		result, err := converter.New().Convert(context.Background(), in)
		if err != nil {
			t.Fatalf("%s: %v", source, err)
		}
		if got := result.Manifests[0].Spec.Container.Env; !slices.Equal(got, env) {
			t.Errorf("%s: env = %v", source, got)
		}
	}
}

func TestVariablesOfARepositoryWithComposeFileAreRefused(t *testing.T) {
	dir := repository(t, map[string]string{"compose.yaml": "services:\n  web:\n    image: nginx\n"})
	_, err := converter.New().Convert(context.Background(), converter.ConvertInput{
		GitURL: dir, Env: []manifest.EnvVar{{Name: "A", Value: "1"}},
	})
	if !errors.Is(err, manifest.ErrInvalidManifest) {
		t.Errorf("err = %v", err)
	}
}

func TestPathsOfThePlaneAreNotCloned(t *testing.T) {
	dir := t.TempDir()
	for _, url := range []string{dir, "file://" + dir, "repo", "../repo", "git://example.com/r"} {
		_, err := converter.New().Convert(context.Background(), converter.ConvertInput{GitURL: url})
		if !errors.Is(err, manifest.ErrInvalidManifest) {
			t.Errorf("%s: err = %v", url, err)
		}
		if _, err := converter.BuildGitContext(url, "main", "", "Dockerfile"); !errors.Is(err, manifest.ErrInvalidManifest) {
			t.Errorf("%s: context err = %v", url, err)
		}
	}
	for _, url := range []string{"https://example.com/r.git", "http://git.lan/r", "ssh://git@example.com/r", "git@example.com:o/r.git"} {
		if err := manifest.CheckGitURL(url); err != nil {
			t.Errorf("%s: %v", url, err)
		}
	}
}
