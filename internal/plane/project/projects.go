package project

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/middleware"
	"github.com/codifystudios/tidefly/internal/plane/models"
	"github.com/codifystudios/tidefly/internal/plane/nodes"
	"github.com/codifystudios/tidefly/internal/plane/platform/logger"
	"github.com/danielgtaylor/huma/v2"
)

type listOutput struct {
	Body []models.Project
}

type createBody struct {
	Name        string  `json:"name"                  minLength:"1" maxLength:"128"`
	Description string  `json:"description,omitempty" maxLength:"512"`
	Color       string  `json:"color,omitempty"       minLength:"4" maxLength:"9"`
	WorkerID    *string `json:"worker_id,omitempty" maxLength:"64" doc:"Server of the project: a worker ID, empty for the plane. Left out, the first deploy chooses."`
}

type createInput struct {
	Body createBody
}

type createOutput struct {
	Body *models.Project
}

type getInput struct {
	ID string `path:"id"`
}

type getOutput struct {
	Body *models.Project
}

type updateBody struct {
	Name        string  `json:"name,omitempty"        minLength:"1" maxLength:"128"`
	Description string  `json:"description,omitempty" maxLength:"512"`
	Color       string  `json:"color,omitempty"       minLength:"4" maxLength:"9"`
	WorkerID    *string `json:"worker_id,omitempty" maxLength:"64" doc:"Server of the project, only while it has no services"`
}

type updateInput struct {
	ID   string `path:"id"`
	Body updateBody
}

type updateOutput struct {
	Body *models.Project
}

type deleteInput struct {
	ID string `path:"id"`
}

type listContainersInput struct {
	ID string `path:"id"`
}

type listContainersOutput struct {
	Body []runtime.Container
}

func (h *Handler) list(ctx context.Context, _ *struct{}) (*listOutput, error) {
	claims := middleware.UserFromHumaCtx(ctx)
	if claims == nil {
		return nil, huma.Error401Unauthorized("unauthorized")
	}
	isAdmin := claims.Role == string(models.RoleAdmin)
	list, err := h.svc.ListForUser(claims.UserID, isAdmin)
	if err != nil {
		return nil, err
	}
	return &listOutput{Body: list}, nil
}

func (h *Handler) create(ctx context.Context, input *createInput) (*createOutput, error) {
	if input.Body.Color == "" {
		input.Body.Color = "#6366f1"
	}
	networkName := "tidefly_" + input.Body.Name
	if err := h.checkNew(ctx, input.Body.Name, input.Body.WorkerID); err != nil {
		return nil, err
	}
	p := &models.Project{
		Name:        input.Body.Name,
		Description: input.Body.Description,
		Color:       input.Body.Color,
		NetworkName: networkName,
		WorkerID:    input.Body.WorkerID,
	}
	if err := h.svc.Create(p); err != nil {
		h.log.Audit(ctx, logger.AuditEntry{
			Action:  logger.AuditProjectCreate,
			Success: false,
			Details: fmt.Sprintf("name=%s db_create_failed err=%s", input.Body.Name, err),
		})
		return nil, fmt.Errorf("create project: %w", err)
	}
	h.log.Audit(ctx, logger.AuditEntry{
		Action:     logger.AuditProjectCreate,
		ResourceID: p.ID,
		Success:    true,
		Details:    fmt.Sprintf("name=%s network=%s", p.Name, networkName),
	})
	return &createOutput{Body: p}, nil
}

func (h *Handler) get(ctx context.Context, input *getInput) (*getOutput, error) {
	if err := h.require(ctx, input.ID); err != nil {
		return nil, err
	}
	p, err := h.svc.GetByID(input.ID)
	if err != nil {
		return nil, huma.Error404NotFound("project not found")
	}
	return &getOutput{Body: &p}, nil
}

func (h *Handler) update(ctx context.Context, input *updateInput) (*updateOutput, error) {
	p, err := h.svc.GetByID(input.ID)
	if err != nil {
		return nil, huma.Error404NotFound("project not found")
	}
	if input.Body.WorkerID != nil {
		if err := h.move(ctx, &p, *input.Body.WorkerID); err != nil {
			return nil, err
		}
	}
	changes, err := h.svc.Update(&p, UpdateFields{
		Name:        input.Body.Name,
		Description: input.Body.Description,
		Color:       input.Body.Color,
	})
	h.log.Audit(ctx, logger.AuditEntry{
		Action:     logger.AuditProjectUpdate,
		ResourceID: p.ID,
		Success:    err == nil,
		Details:    fmt.Sprintf("name=%s changes: %v", p.Name, changes),
	})
	if err != nil {
		return nil, err
	}
	return &updateOutput{Body: &p}, nil
}

func (h *Handler) delete(ctx context.Context, input *deleteInput) (*struct{}, error) {
	p, err := h.svc.GetByID(input.ID)
	if err != nil {
		return nil, huma.Error404NotFound("project not found")
	}
	// Their containers would keep running, without the secrets deleted here.
	used, err := h.svc.HasServices(ctx, p.ID)
	if err != nil {
		return nil, fmt.Errorf("delete project: %w", err)
	}
	if used {
		return nil, huma.Error409Conflict("delete the services of the project first")
	}
	h.dropNetwork(ctx, &p)
	err = h.svc.Delete(&p)
	h.log.Audit(ctx, logger.AuditEntry{
		Action:     logger.AuditProjectDelete,
		ResourceID: p.ID,
		Success:    err == nil,
		Details:    fmt.Sprintf("name=%s network=%s", p.Name, p.NetworkName),
	})
	if err != nil {
		return nil, fmt.Errorf("delete project: %w", err)
	}
	return nil, nil
}

func (h *Handler) listContainers(ctx context.Context, input *listContainersInput) (*listContainersOutput, error) {
	if err := h.require(ctx, input.ID); err != nil {
		return nil, err
	}
	p, err := h.svc.GetByID(input.ID)
	if err != nil {
		return nil, huma.Error404NotFound("project not found")
	}
	workerID := ""
	if p.WorkerID != nil {
		workerID = *p.WorkerID
	}
	rt, err := h.nodes.Runtime(ctx, workerID)
	if errors.Is(err, nodes.ErrOffline) {
		return nil, huma.Error503ServiceUnavailable("the server of this project is offline")
	}
	if err != nil {
		return nil, fmt.Errorf("server of the project: %w", err)
	}
	all, err := rt.ListContainers(ctx, true)
	if err != nil {
		return nil, fmt.Errorf("list containers: %w", err)
	}
	name := h.nodes.Name(ctx, workerID)
	result := make([]runtime.Container, 0)
	for _, ct := range all {
		if runtime.Owned(ct.Labels) && slices.Contains(ct.Networks, p.NetworkName) {
			ct.WorkerID, ct.WorkerName = workerID, name
			result = append(result, ct)
		}
	}
	return &listContainersOutput{Body: result}, nil
}
