package container

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/manifest"
	"github.com/codifystudios/tidefly/internal/plane/models"
	"github.com/codifystudios/tidefly/internal/plane/platform/eventbus"
	"github.com/codifystudios/tidefly/internal/plane/platform/logger"
)

type listInput struct {
	All bool `query:"all" doc:"Include stopped containers"`
}

type listOutput struct {
	Body []runtime.Container
}

type getInput struct {
	ID     string `path:"id"`
	Worker string `query:"worker" doc:"ID of the worker the container is on, empty for the plane"`
}

type getOutput struct {
	Body *runtime.ContainerDetails
}

type startInput struct {
	ID     string `path:"id"`
	Worker string `query:"worker" doc:"ID of the worker the container is on, empty for the plane"`
}

type startOutput struct {
	Body struct {
		Status string `json:"status"`
	}
}

type stopInput struct {
	ID     string `path:"id"`
	Worker string `query:"worker" doc:"ID of the worker the container is on, empty for the plane"`
}

type stopOutput struct {
	Body struct {
		Status string `json:"status"`
	}
}

type restartInput struct {
	ID     string `path:"id"`
	Worker string `query:"worker" doc:"ID of the worker the container is on, empty for the plane"`
}

type restartOutput struct {
	Body struct {
		Status string `json:"status"`
	}
}

func (h *Handler) list(ctx context.Context, input *listInput) (*listOutput, error) {
	list, _, err := h.nodes.Containers(ctx, input.All)
	if err != nil {
		return nil, fmt.Errorf("list containers: %w", err)
	}
	filtered, err := h.visible(ctx, list)
	if err != nil {
		return nil, huma401("unauthorized")
	}
	return &listOutput{Body: filtered}, nil
}

func (h *Handler) get(ctx context.Context, input *getInput) (*getOutput, error) {
	t, err := h.authorize(ctx, input.Worker, input.ID)
	if err != nil {
		return nil, err
	}
	hideSecrets(t.ContainerDetails)
	return &getOutput{Body: t.ContainerDetails}, nil
}

func (h *Handler) start(ctx context.Context, input *startInput) (*startOutput, error) {
	t, err := h.authorize(ctx, input.Worker, input.ID)
	if err != nil {
		return nil, err
	}
	h.setStatus(t, models.ServiceStatusRunning)
	err = t.rt.StartContainer(ctx, t.ID)
	h.log.Audit(ctx, logger.AuditEntry{
		Action: logger.AuditContainerStart, ResourceID: t.ID, Success: err == nil,
	})
	if err != nil {
		return nil, fmt.Errorf("start container: %w", err)
	}
	h.publishContainerEvent(ctx, t, eventbus.EventContainerUpdated)
	out := &startOutput{}
	out.Body.Status = "started"
	return out, nil
}

func (h *Handler) stop(ctx context.Context, input *stopInput) (*stopOutput, error) {
	t, err := h.authorize(ctx, input.Worker, input.ID)
	if err != nil {
		return nil, err
	}
	h.setStatus(t, models.ServiceStatusStopped)
	err = t.rt.StopContainer(ctx, t.ID, runtime.StopOptions{})
	h.log.Audit(ctx, logger.AuditEntry{
		Action: logger.AuditContainerStop, ResourceID: t.ID, Success: err == nil,
	})
	if err != nil {
		// It still runs, and the reconciler has to keep looking after it.
		h.setStatus(t, models.ServiceStatusRunning)
		return nil, fmt.Errorf("stop container: %w", err)
	}
	h.publishContainerEvent(ctx, t, eventbus.EventContainerUpdated)
	out := &stopOutput{}
	out.Body.Status = "stopped"
	return out, nil
}

func (h *Handler) restart(ctx context.Context, input *restartInput) (*restartOutput, error) {
	t, err := h.authorize(ctx, input.Worker, input.ID)
	if err != nil {
		return nil, err
	}
	h.setStatus(t, models.ServiceStatusRestarting)
	err = t.rt.RestartContainer(ctx, t.ID, runtime.StopOptions{})
	h.log.Audit(ctx, logger.AuditEntry{
		Action: logger.AuditContainerRestart, ResourceID: t.ID, Success: err == nil,
	})
	if err != nil {
		h.setStatus(t, models.ServiceStatusFailed)
		return nil, fmt.Errorf("restart container: %w", err)
	}
	h.setStatus(t, models.ServiceStatusRunning)
	h.publishContainerEvent(ctx, t, eventbus.EventContainerUpdated)
	out := &restartOutput{}
	out.Body.Status = "restarted"
	return out, nil
}

// setStatus records what the user did with the service of the container, if it
// has one on that server.
func (h *Handler) setStatus(t target, status models.ServiceStatus) {
	column, value := "id", t.Labels[runtime.LabelServiceID]
	if value == "" {
		column, value = "name", t.Labels["tidefly.service"]
	}
	if value != "" {
		h.db.Model(&models.Service{}).Where(column+" = ? AND worker_id = ?", value, t.WorkerID).
			Update("status", status)
	}
}

func (h *Handler) publishContainerEvent(ctx context.Context, t target, evtType string) {
	ct, err := t.rt.GetContainer(ctx, t.ID)
	if err != nil {
		return
	}
	h.bus.Publish(eventbus.Event{
		Type:  evtType,
		Topic: eventbus.TopicContainers,
		Payload: eventbus.ContainerUpdatedPayload{
			ID: ct.ID, Name: ct.Name, Status: string(ct.Status), State: ct.State,
		},
	})
}

// hideSecrets blanks the variables that hold secrets of a project.
func hideSecrets(d *runtime.ContainerDetails) {
	names := strings.Split(d.Labels[manifest.LabelSecretEnv], ",")
	for i, v := range d.Env {
		if name, _, ok := strings.Cut(v, "="); ok && slices.Contains(names, name) {
			d.Env[i] = name + "=<secret>"
		}
	}
}
