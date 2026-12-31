package project

import (
	"context"
	"errors"
	"fmt"

	"github.com/danielgtaylor/huma/v2"
	"gorm.io/gorm"

	"github.com/codifystudios/tidefly/internal/plane/manifest"
	"github.com/codifystudios/tidefly/internal/plane/platform/logger"
	"github.com/codifystudios/tidefly/internal/plane/secret"
)

type listSecretsInput struct {
	ID string `path:"id"`
}

type listSecretsOutput struct{ Body []secret.SecretInfo }

type SecretPath struct {
	ID   string `path:"id"`
	Name string `path:"name" maxLength:"128"`
}

type setSecretInput struct {
	SecretPath
	Body struct {
		Value string `json:"value" minLength:"1" maxLength:"65536" writeOnly:"true"`
	}
}

type setSecretOutput struct {
	Body struct {
		Version int `json:"version"`
	}
}

func (h *Handler) listSecrets(ctx context.Context, input *listSecretsInput) (*listSecretsOutput, error) {
	if err := h.requireProject(ctx, input.ID); err != nil {
		return nil, err
	}
	list, err := h.secrets.List(ctx, input.ID)
	if err != nil {
		return nil, err
	}
	return &listSecretsOutput{Body: list}, nil
}

func (h *Handler) setSecret(ctx context.Context, input *setSecretInput) (*setSecretOutput, error) {
	if err := h.requireProject(ctx, input.ID); err != nil {
		return nil, err
	}
	if !manifest.SecretName.MatchString(input.Name) {
		return nil, huma.Error422UnprocessableEntity("a name holds letters, digits, dots, dashes and underscores")
	}
	version, err := h.secrets.Set(ctx, input.ID, input.Name, input.Body.Value)
	h.auditSecret(ctx, input.SecretPath, "set", err)
	if err != nil {
		return nil, err
	}
	out := &setSecretOutput{}
	out.Body.Version = version
	return out, nil
}

func (h *Handler) deleteSecret(ctx context.Context, input *SecretPath) (*struct{}, error) {
	if err := h.requireProject(ctx, input.ID); err != nil {
		return nil, err
	}
	err := h.secrets.Delete(ctx, input.ID, input.Name)
	h.auditSecret(ctx, *input, "delete", err)
	switch {
	case errors.Is(err, secret.ErrInUse):
		return nil, huma.Error409Conflict(err.Error())
	case errors.Is(err, gorm.ErrRecordNotFound):
		return nil, huma.Error404NotFound("secret not found")
	case err != nil:
		return nil, fmt.Errorf("delete secret: %w", err)
	}
	return nil, nil
}

// requireProject lets members and administrators through to a project that
// exists.
func (h *Handler) requireProject(ctx context.Context, id string) error {
	if err := h.require(ctx, id); err != nil {
		return err
	}
	if _, err := h.svc.GetByID(id); err != nil {
		return huma.Error404NotFound("project not found")
	}
	return nil
}

func (h *Handler) auditSecret(ctx context.Context, in SecretPath, action string, err error) {
	h.log.Audit(ctx, logger.AuditEntry{
		Action:     logger.AuditProjectUpdate,
		ResourceID: in.ID,
		Success:    err == nil,
		Details:    fmt.Sprintf("secret=%s action=%s", in.Name, action),
	})
}
