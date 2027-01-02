package installer_test

import (
	"bytes"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/codifystudios/tidefly/internal/installer/setup"
)

// fakeDocker records its calls. Only shell builtins: its PATH has nothing else.
const fakeDocker = `#!/bin/sh
printf '%s\n' "$*" >>"$FAKE_LOG"
case "$*" in
*"$FAKE_FAIL"*) echo "it broke"; exit 1 ;;
esac
case "$1" in
inspect) echo healthy ;;
volume) exit 1 ;;
ps) echo c1 ;;
network) if [ "$2" = ls ]; then echo tidefly_internal; echo other; fi ;;
esac
`

// host is a server that exists only in temporary directories.
type host struct {
	t           *testing.T
	dir, socket string
	log         string
	api         *httptest.Server
	admins      []map[string]string
	root        bool
	// noSocket leaves --socket out, to use what an earlier run saved.
	noSocket  bool
	jail      string
	portStart string
}

func newHost(t *testing.T) *host {
	t.Helper()
	tmp := t.TempDir()
	h := &host{t: t, dir: filepath.Join(tmp, "plane"), log: filepath.Join(tmp, "calls"), jail: filepath.Join(tmp, "jail.local")}
	bin := filepath.Join(tmp, "bin")
	if err := os.Mkdir(bin, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "docker"), []byte(fakeDocker), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	t.Setenv("TIDEFLY_DIR", h.dir)
	t.Setenv("FAKE_LOG", h.log)
	t.Setenv("FAKE_FAIL", "nothing fails")
	t.Setenv("TIDEFLY_ADMIN_PASSWORD", "")

	// A path under t.TempDir can be too long for a socket.
	sockets, err := os.MkdirTemp("", "tf")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(sockets) })
	h.socket = filepath.Join(sockets, "docker.sock")
	l, err := (&net.ListenConfig{}).Listen(t.Context(), "unix", h.socket)
	if err != nil {
		t.Fatal(err)
	}
	// Answers the question for the limits of the runtime with nothing.
	srv := &http.Server{Handler: http.NotFoundHandler()} //nolint:gosec // test server on a local socket
	go func() { _ = srv.Serve(l) }()
	t.Cleanup(func() { _ = srv.Close() })

	h.api = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/setup/admin" {
			var body map[string]string
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			h.admins = append(h.admins, body)
			w.WriteHeader(http.StatusCreated)
		}
	}))
	t.Cleanup(h.api.Close)
	return h
}

// run starts the installer without a terminal unless answers are given.
func (h *host) run(answers string, args ...string) (string, error) {
	h.t.Helper()
	var out bytes.Buffer
	cmd := setup.NewCommand(setup.Options{
		In:        strings.NewReader(answers),
		Out:       &out,
		Terminal:  answers != "",
		Secret:    func() (string, error) { return "a long password", nil },
		API:       h.api.URL,
		Root:      h.root,
		Jail:      h.jail,
		PortStart: h.portStart,
	})
	if !h.noSocket && (len(args) == 0 || args[0] != "uninstall") {
		args = append(args, "--socket", h.socket)
	}
	cmd.SetArgs(args)
	err := cmd.ExecuteContext(h.t.Context())
	return out.String(), err
}

func (h *host) read(name string) string {
	h.t.Helper()
	data, err := os.ReadFile(filepath.Join(h.dir, name))
	if err != nil {
		h.t.Fatal(err)
	}
	return string(data)
}

func (h *host) calls() string {
	data, err := os.ReadFile(h.log)
	if err != nil {
		return ""
	}
	_ = os.Remove(h.log)
	return string(data)
}

var refuse = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusForbidden) })

func wantInOrder(t *testing.T, got string, parts ...string) {
	t.Helper()
	rest := got
	for _, part := range parts {
		_, after, found := strings.Cut(rest, part)
		if !found {
			t.Fatalf("%q is missing or out of order in:\n%s", part, got)
		}
		rest = after
	}
}
