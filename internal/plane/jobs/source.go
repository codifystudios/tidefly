package jobs

import (
	"fmt"

	"github.com/codifystudios/tidefly/internal/plane/manifest"
	"github.com/codifystudios/tidefly/internal/plane/models"
	"gorm.io/gorm"
)

// SecretResolver decrypts a stored Git credential.
type SecretResolver interface {
	ResolveSecret(encrypted string) (string, error)
}

// GitToken looks up the credential of an integration. An empty ID needs none.
func GitToken(db *gorm.DB, secrets SecretResolver, id string) (string, error) {
	if id == "" {
		return "", nil
	}
	var in models.GitIntegration
	if err := db.First(&in, "id = ?", id).Error; err != nil {
		return "", fmt.Errorf("load git integration %s: %w", id, err)
	}
	token, err := secrets.ResolveSecret(in.SecretEncrypted)
	if err != nil {
		return "", fmt.Errorf("decrypt git credential %s: %w", id, err)
	}
	return token, nil
}

// GitSource returns how to rebuild a service deployed from a Git Dockerfile.
func GitSource(labels map[string]string, image string) (*manifest.ResolvedBuild, bool) {
	url, file := labels["tidefly.git-url"], labels["tidefly.dockerfile-path"]
	if url == "" || file == "" {
		return nil, false
	}
	return &manifest.ResolvedBuild{
		IsGit:          true,
		GitURL:         url,
		Branch:         labels["tidefly.git-branch"],
		DockerfilePath: file,
		Tag:            image,
	}, true
}
