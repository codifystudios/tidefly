package setup

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"os"
	"os/exec"
	"os/user"
	"strings"
	"time"

	"github.com/codifystudios/tidefly/internal/installer/env"
	planeruntime "github.com/codifystudios/tidefly/internal/plane/infra/runtime"
)

const jail = `[DEFAULT]
bantime  = 1h
findtime = 10m
maxretry = 5
backend  = systemd

[sshd]
enabled = true
port    = ssh
logpath = %(sshd_log)s
maxretry = 3
`

func defaultSocket(rt string) string {
	if rt == podman {
		return planeruntime.DefaultPodmanSocket()
	}
	return "/var/run/docker.sock"
}

// available reports whether the runtime is installed and its socket answers.
func available(ctx context.Context, rt, socket string) bool {
	if _, err := exec.LookPath(rt); err != nil {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	conn, err := (&net.Dialer{}).DialContext(ctx, "unix", socket)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

func (r *resolver) chooseRuntime(ctx context.Context) error {
	saved := env.Get(r.cfg.envFile(), "RUNTIME_TYPE")
	socket := func(rt string) string {
		if r.f.socket != "" {
			return r.f.socket
		}
		if before := env.Get(r.cfg.envFile(), "RUNTIME_SOCKET"); rt == saved && before != "" {
			return before
		}
		return defaultSocket(rt)
	}
	rt := r.f.runtime
	if rt == "" {
		rt = saved
	}
	if rt == "" {
		hasDocker, hasPodman := available(ctx, docker, socket(docker)), available(ctx, podman, socket(podman))
		def := docker
		if hasPodman && !hasDocker {
			def = podman
		}
		switch {
		case hasDocker != hasPodman:
			rt = def
		case r.p.terminal:
			var err error
			if rt, err = r.value("runtime", "", "Container runtime (docker or podman)", def); err != nil {
				return err
			}
		default:
			// Everything else depends on the runtime, so nothing more is checked.
			return errors.New("without a terminal these are needed:\n  --runtime")
		}
	}
	if rt != docker && rt != podman {
		return fmt.Errorf("unknown runtime %q", rt)
	}
	r.cfg.runtime, r.cfg.socket = rt, socket(rt)
	if available(ctx, rt, r.cfg.socket) {
		return nil
	}
	r.cfg.needsRuntime = true
	if r.f.installRuntime {
		return nil
	}
	if r.p.terminal {
		ok, err := r.p.confirm(rt+" does not answer on "+r.cfg.socket+". Set it up now?", true)
		if err != nil || ok {
			return err
		}
	}
	return fmt.Errorf("%s does not answer on %s; start it or pass --install-runtime", rt, r.cfg.socket)
}

// installRuntime installs what is missing and turns on the socket of Podman.
func installRuntime(ctx context.Context, rt string, root bool) error {
	if _, err := exec.LookPath(rt); err != nil {
		switch rt {
		case docker:
			if !root {
				return errors.New("installing Docker needs root")
			}
			if err := run(ctx, "sh", "-c", "set -e; s=$(mktemp); curl -fsSL https://get.docker.com -o \"$s\"; sh \"$s\"; rm -f \"$s\""); err != nil {
				return fmt.Errorf("install docker: %w", err)
			}
		default:
			if !root {
				return errors.New("installing Podman needs root")
			}
			if err := installPackage(ctx, podman); err != nil {
				return err
			}
			// Podman runs compose files only with a provider.
			if err := installPackage(ctx, "podman-compose"); err != nil {
				return err
			}
		}
	}
	if rt == docker {
		if root {
			return run(ctx, "systemctl", "enable", "--now", "docker")
		}
		return nil
	}
	if root {
		return run(ctx, "systemctl", "enable", "--now", "podman.socket")
	}
	if err := run(ctx, "systemctl", "--user", "enable", "--now", "podman.socket"); err != nil {
		return err
	}
	// Without lingering the containers stop when the user logs out.
	u, err := user.Current()
	if err != nil {
		return err
	}
	return run(ctx, "loginctl", "enable-linger", u.Username)
}

func installFail2ban(ctx context.Context, jailFile string, out io.Writer) error {
	if err := installPackage(ctx, "fail2ban"); err != nil {
		return err
	}
	// Whoever has a jail already keeps it.
	f, err := os.OpenFile(jailFile, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	switch {
	case errors.Is(err, fs.ErrExist):
		_, _ = fmt.Fprintf(out, "  %s is already there and stays.\n", jailFile)
	case err != nil:
		return err
	default:
		_, err = f.WriteString(jail)
		if err = errors.Join(err, f.Close()); err != nil {
			return err
		}
	}
	return run(ctx, "systemctl", "enable", "--now", "fail2ban")
}

func installPackage(ctx context.Context, name string) error {
	managers := [][]string{
		{"apt-get", "install", "-y"},
		{"dnf", "install", "-y"},
		{"pacman", "-S", "--noconfirm"},
		{"zypper", "install", "-y"},
	}
	for _, m := range managers {
		if _, err := exec.LookPath(m[0]); err != nil {
			continue
		}
		if m[0] == "apt-get" {
			if err := run(ctx, "apt-get", "update"); err != nil {
				return err
			}
		}
		if err := run(ctx, m[0], append(m[1:], name)...); err != nil {
			return fmt.Errorf("install %s: %w", name, err)
		}
		return nil
	}
	return fmt.Errorf("no known package manager; install %s yourself", name)
}

// run shows the output of the command only if it fails.
func run(ctx context.Context, name string, args ...string) error {
	out, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s: %s: %w", name, strings.TrimSpace(string(out)), err)
	}
	return nil
}
