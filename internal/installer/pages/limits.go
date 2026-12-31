package pages

import (
	"context"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime/docker"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime/podman"
)

type missingLimits []string

// checkLimits asks the runtime that was set up what it cannot enforce.
func checkLimits(cfg SetupConfig) tea.Cmd {
	return func() tea.Msg {
		connect := func() (runtime.Runtime, error) { return docker.New(cfg.SocketPath, nil) }
		if runtime.RuntimeType(cfg.Runtime) == runtime.RuntimePodman {
			connect = func() (runtime.Runtime, error) { return podman.New(cfg.SocketPath, nil) }
		}
		rt, err := connect()
		if err != nil {
			return nil
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		info, err := rt.SystemInfo(ctx)
		if err != nil {
			return nil
		}
		return missingLimits(info.MissingLimits)
	}
}
