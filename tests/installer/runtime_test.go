package installer_test

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// tool puts a program of the given name on the PATH of the host.
func (h *host) tool(name string) {
	h.t.Helper()
	script := "#!/bin/sh\nprintf '%s %s\\n' " + name + " \"$*\" >>\"$FAKE_LOG\"\n"
	if err := os.WriteFile(filepath.Join(os.Getenv("PATH"), name), []byte(script), 0o700); err != nil {
		h.t.Fatal(err)
	}
}

func TestRuntimeThatDoesNotAnswer(t *testing.T) {
	h := newHost(t)
	h.socket += ".gone"
	args := withDomain("--skip-admin")

	_, err := h.run("", args...)
	if err == nil || !strings.Contains(err.Error(), "--runtime") {
		t.Errorf("without a runtime: %v", err)
	}
	_, err = h.run("", append(args, "--runtime", "docker")...)
	if err == nil || !strings.Contains(err.Error(), "--install-runtime") {
		t.Errorf("without permission to set it up: %v", err)
	}
	if _, err = h.run("docker\nn\n", args...); err == nil {
		t.Error("went on although the answer was no")
	}
	if _, err = h.run("", append(args, "--runtime", "lxc")...); err == nil {
		t.Error("accepted an unknown runtime")
	}
	if calls := h.calls(); calls != "" {
		t.Errorf("something ran:\n%s", calls)
	}
}

func TestSetUpPodman(t *testing.T) {
	args := withDomain("--runtime", "podman", "--install-runtime", "--skip-admin")

	t.Run("needs root to install", func(t *testing.T) {
		h := newHost(t)
		h.socket += ".gone"
		if _, err := h.run("", args...); err == nil || !strings.Contains(err.Error(), "needs root") {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("turns on the socket of the user", func(t *testing.T) {
		h := newHost(t)
		h.socket += ".gone"
		h.tool("podman")
		h.tool("systemctl")
		h.tool("loginctl")
		if _, err := h.run("", args...); err == nil || !strings.Contains(err.Error(), "still does not answer") {
			t.Errorf("err = %v", err)
		}
		wantInOrder(t, h.calls(), "systemctl --user enable --now podman.socket", "loginctl enable-linger ")
	})
	t.Run("installs the package as root", func(t *testing.T) {
		h := newHost(t)
		h.socket += ".gone"
		h.root = true
		h.tool("apt-get")
		h.tool("systemctl")
		if _, err := h.run("", args...); err == nil {
			t.Fatal("no error")
		}
		wantInOrder(t, h.calls(), "apt-get update", "apt-get install -y podman", "apt-get install -y podman-compose",
			"systemctl enable --now podman.socket")
	})
}

// Without polkit only root may switch lingering on, also when it already is.
func TestLinger(t *testing.T) {
	args := withDomain("--runtime", "podman", "--skip-admin")
	for name, tt := range map[string]struct {
		loginctl string
		want     string
	}{
		"already on": {loginctl: "echo yes"},
		"refused":    {loginctl: `[ "$1" = show-user ] && echo no && exit 0; exit 1`, want: "sudo loginctl enable-linger"},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHost(t)
			script := "#!/bin/sh\n" + tt.loginctl + "\n"
			if err := os.WriteFile(filepath.Join(os.Getenv("PATH"), "loginctl"), []byte(script), 0o700); err != nil {
				t.Fatal(err)
			}
			// The fake Podman answers nothing else, so the run ends later anyway.
			h.tool("podman")
			_, err := h.run("", args...)
			got := err != nil && strings.Contains(err.Error(), "linger")
			if got != (tt.want != "") || got && !strings.Contains(err.Error(), tt.want) {
				t.Errorf("err = %v", err)
			}
		})
	}
}

func TestRootlessWebPorts(t *testing.T) {
	h := newHost(t)
	h.tool("podman")
	h.portStart = filepath.Join(t.TempDir(), "ports")
	if err := os.WriteFile(h.portStart, []byte("1024\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := h.run("", withDomain("--runtime", "podman", "--skip-admin")...)
	if err == nil || !strings.Contains(err.Error(), "ip_unprivileged_port_start=80") {
		t.Errorf("err = %v", err)
	}
	if calls := h.calls(); strings.Contains(calls, "up -d") {
		t.Errorf("installed anyway:\n%s", calls)
	}
}

func TestFail2ban(t *testing.T) {
	h := newHost(t)
	h.root = true
	h.tool("dnf")
	h.tool("systemctl")
	args := withDomain("--runtime", "docker", "--skip-admin", "--fail2ban")
	if out, err := h.run("", args...); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	wantInOrder(t, h.calls(), "up -d backend", "dnf install -y fail2ban", "systemctl enable --now fail2ban")
	if data, err := os.ReadFile(h.jail); err != nil || !strings.Contains(string(data), "[sshd]") {
		t.Fatalf("jail = %q, %v", data, err)
	}

	if err := os.WriteFile(h.jail, []byte("my own"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := h.run("", args...); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(h.jail); string(data) != "my own" {
		t.Errorf("replaced the jail of the user: %q", data)
	}
}

func TestFail2banFailureKeepsTidefly(t *testing.T) {
	h := newHost(t)
	h.root = true
	args := withDomain("--runtime", "docker", "--skip-admin", "--fail2ban")
	out, err := h.run("", args...)
	if err != nil {
		t.Fatal(err)
	}
	wantInOrder(t, out, "Fail2ban is not set up")
	if calls := h.calls(); strings.Contains(calls, "--volumes") {
		t.Errorf("rolled back:\n%s", calls)
	}
}

func TestAdministratorProblems(t *testing.T) {
	for name, args := range map[string][]string{
		"short password": {"--admin-email", "a@example.org", "--admin-first-name", "A", "--admin-last-name", "B"},
		"no last name":   {"--admin-email", "a@example.org", "--admin-first-name", "A"},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHost(t)
			t.Setenv("TIDEFLY_ADMIN_PASSWORD", "short")
			if _, err := h.run("", withDomain(append(args, "--runtime", "docker")...)...); err == nil {
				t.Error("accepted")
			}
			if calls := h.calls(); strings.Contains(calls, "up -d") {
				t.Errorf("installed anyway:\n%s", calls)
			}
		})
	}
	t.Run("the backend refuses", func(t *testing.T) {
		h := newHost(t)
		h.api.Config.Handler = refuse
		_, err := h.run("", production...)
		if err == nil {
			t.Fatal("no password was given")
		}
		t.Setenv("TIDEFLY_ADMIN_PASSWORD", "a long password")
		out, err := h.run("", production...)
		if err == nil || !strings.Contains(err.Error(), "403") {
			t.Fatalf("%v\n%s", err, out)
		}
		if calls := h.calls(); strings.Contains(calls, "--volumes") {
			t.Errorf("rolled back a running Tidefly:\n%s", calls)
		}
	})
}

func TestExistingAccount(t *testing.T) {
	h := newHost(t)
	h.api.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			w.WriteHeader(http.StatusConflict)
		}
	})
	t.Setenv("TIDEFLY_ADMIN_PASSWORD", "a long password")
	out, err := h.run("", production...)
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	wantInOrder(t, out, "was not created")
	if strings.Contains(out, "is ready") {
		t.Errorf("reported an account that does not exist:\n%s", out)
	}
}

func TestDevelopmentWaits(t *testing.T) {
	h := newHost(t)
	// The administrator, then Enter once the backend runs.
	out, err := h.run("admin@example.org\nAda\nByron\n\n", "--runtime", "docker", "--dev")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	wantInOrder(t, out, "Press Enter", "Administrator admin@example.org is ready.")
}
