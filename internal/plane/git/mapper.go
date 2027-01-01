package git

import (
	"time"

	"github.com/codifystudios/tidefly/internal/plane/models"
)

type integrationResponse struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Provider   string   `json:"provider" enum:"github,gitlab,gitea,bitbucket"`
	BaseURL    string   `json:"base_url,omitempty"`
	AuthType   string   `json:"auth_type"`
	IsOwner    bool     `json:"is_owner"`
	ProjectIDs []string `json:"project_ids"`
	CreatedAt  string   `json:"created_at"`
	UpdatedAt  string   `json:"updated_at"`
}

func toIntegrationResponse(m *models.GitIntegration, currentUserID string) integrationResponse {
	isOwner := m.UserID == currentUserID
	projectIDs := make([]string, 0, len(m.Shares))
	if isOwner {
		for _, s := range m.Shares {
			projectIDs = append(projectIDs, s.ProjectID)
		}
	}
	return integrationResponse{
		ID: m.ID, Name: m.Name, Provider: m.Provider, BaseURL: m.BaseURL,
		AuthType: m.AuthType, IsOwner: isOwner, ProjectIDs: projectIDs,
		CreatedAt: m.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt: m.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

func toIntegrationResponses(integrations []models.GitIntegration, currentUserID string) []integrationResponse {
	res := make([]integrationResponse, len(integrations))
	for i := range integrations {
		res[i] = toIntegrationResponse(&integrations[i], currentUserID)
	}
	return res
}
