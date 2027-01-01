package system

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/moby/moby/api/types/jsonstream"
	"github.com/moby/moby/client"

	"github.com/codifystudios/tidefly/internal/plane/platform/eventbus"
	"github.com/codifystudios/tidefly/internal/plane/selfupdate"
)

const (
	systemUpdateID = "system-update"
)

type UpdateInput struct{}

type UpdateOutput struct {
	Body struct {
		Message    string   `json:"message"`
		Components []string `json:"components"`
	}
}

var componentImages = map[string]string{
	componentPlane: "ghcr.io/codifystudios/tidefly-plane",
	componentUI:    "ghcr.io/codifystudios/tidefly-ui",
}

func containerName(component string) string {
	name := os.Getenv("TIDEFLY_CONTAINER_NAME")
	switch component {
	case componentPlane:
		if name != "" {
			return name
		}
		return "tidefly_backend"
	case componentUI:
		return "tidefly_ui"
	}
	return ""
}

func (h *Handler) updateSelf(ctx context.Context, _ *UpdateInput) (*UpdateOutput, error) {
	info, err := h.fetchVersionInfo(ctx)
	if err != nil {
		return nil, huma.Error503ServiceUnavailable("cannot reach GitHub: " + err.Error())
	}
	if !info.AnyUpdateAvailable {
		out := &UpdateOutput{}
		out.Body.Message = "all components are up to date"
		return out, nil
	}

	var toUpdate []ComponentVersion
	for _, c := range info.Components {
		if _, ok := componentImages[c.Name]; ok && c.UpdateAvailable {
			toUpdate = append(toUpdate, c)
		}
	}

	if len(toUpdate) == 0 {
		out := &UpdateOutput{}
		out.Body.Message = "the plane and the dashboard are up to date; agents are updated on their servers"
		return out, nil
	}

	var names []string
	for _, c := range toUpdate {
		names = append(names, c.Name)
	}

	go func() {
		bgCtx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
		defer cancel()
		if err := h.pullAndRestartAll(bgCtx, toUpdate); err != nil {
			h.log.Errorw("self_update", "update failed", "error", err.Error())
			h.publishFailed(err.Error())
		}
	}()

	out := &UpdateOutput{}
	out.Body.Message = "update initiated — services will restart shortly"
	out.Body.Components = names
	return out, nil
}

func (h *Handler) pullAndRestartAll(ctx context.Context, components []ComponentVersion) error {
	h.log.Info("self_update", fmt.Sprintf("pullAndRestartAll started for %d components", len(components)))

	cli, err := selfupdate.Client()
	if err != nil {
		return fmt.Errorf("runtime client: %w", err)
	}
	defer func() { _ = cli.Close() }()

	// Everything is fetched before anything changes.
	for _, c := range components {
		img, ok := componentImages[c.Name]
		if !ok {
			continue
		}
		if err := h.pull(ctx, cli, img+":latest"); err != nil {
			return fmt.Errorf("pull %s: %w", img, err)
		}
	}

	// The UI first: replacing the plane ends this process.
	for _, name := range []string{componentUI, componentPlane} {
		if !slices.ContainsFunc(components, func(c ComponentVersion) bool { return c.Name == name }) {
			continue
		}
		cn, image := containerName(name), componentImages[name]+":latest"
		h.publishProgress("restarting", "replacing "+cn)
		if name == componentPlane {
			if err := selfupdate.HandOver(ctx, cli, cn, image); err != nil {
				return fmt.Errorf("update %s: %w", cn, err)
			}
			h.publishProgress("restarting", "the plane restarts in a moment")
			continue
		}
		if err := selfupdate.Swap(ctx, cli, cn, image); err != nil {
			return fmt.Errorf("update %s: %w", cn, err)
		}
		h.publishProgress("restarted", cn+" updated")
	}

	globalVersionCache.set(nil)

	h.bus.Publish(eventbus.Event{
		Type:    eventbus.EventDeployDone,
		Topic:   eventbus.TopicDeploy,
		Payload: eventbus.DeployDonePayload{DeployID: systemUpdateID},
	})
	return nil
}

func (h *Handler) pull(ctx context.Context, cli *client.Client, ref string) error {
	h.publishProgress("pulling", "pulling "+ref)
	rc, err := cli.ImagePull(ctx, ref, client.ImagePullOptions{})
	if err != nil {
		return err
	}
	defer func() { _ = rc.Close() }()
	// Errors after the start of a pull only show in its output. Not every
	// runtime words them in errorDetail.
	for dec := json.NewDecoder(rc); ; {
		var msg struct {
			jsonstream.Message
			Text string `json:"error"`
		}
		err := dec.Decode(&msg)
		switch {
		case errors.Is(err, io.EOF):
			h.publishProgress("pulled", ref+" ready")
			return nil
		case err != nil:
			return err
		case msg.Error != nil && msg.Error.Message != "":
			return errors.New(msg.Error.Message)
		case msg.Text != "":
			return errors.New(msg.Text)
		}
		h.publishProgress("pulling", msg.Status)
	}
}

func (h *Handler) publishProgress(step, message string) {
	h.log.Info("self_update", fmt.Sprintf("[%s] %s", step, message))
	h.bus.Publish(eventbus.Event{
		Type:  eventbus.EventDeployProgress,
		Topic: eventbus.TopicDeploy,
		Payload: eventbus.DeployProgressPayload{
			DeployID: systemUpdateID,
			Step:     step,
			Message:  message,
		},
	})
}

func (h *Handler) publishFailed(errMsg string) {
	h.bus.Publish(eventbus.Event{
		Type:  eventbus.EventDeployFailed,
		Topic: eventbus.TopicDeploy,
		Payload: eventbus.DeployFailedPayload{
			DeployID: systemUpdateID,
			Error:    errMsg,
		},
	})
}
