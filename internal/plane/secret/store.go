// Package secret keeps the secrets of projects and fills them into the
// environment of their services.
package secret

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/codifystudios/tidefly/internal/plane/manifest"
	"github.com/codifystudios/tidefly/internal/plane/models"
	"github.com/codifystudios/tidefly/internal/plane/platform/crypto"
)

var (
	// ErrMissing marks a reference to a secret the project does not have.
	ErrMissing = errors.New("missing secret")
	// ErrInUse marks a secret that services still refer to.
	ErrInUse = errors.New("secret is in use")
)

// Store keeps secrets encrypted. Values go in and only come out into the
// environment of containers.
type Store struct {
	db  *gorm.DB
	key []byte
}

func NewStore(db *gorm.DB, key []byte) *Store { return &Store{db: db, key: key} }

// SecretInfo describes a secret without its value.
type SecretInfo struct {
	Name      string       `json:"name"`
	Version   int          `json:"version"`
	UpdatedAt time.Time    `json:"updated_at"`
	Services  []SecretUser `json:"services"`
}

// SecretUser is a service that refers to a secret.
type SecretUser struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Outdated means the service still runs with an older value.
	Outdated bool `json:"outdated"`
}

// Set stores a new value and returns its version. Services take it over with
// their next deploy.
func (s *Store) Set(ctx context.Context, projectID, name, value string) (int, error) {
	encrypted, err := crypto.EncryptString(s.key, value)
	if err != nil {
		return 0, fmt.Errorf("encrypt secret: %w", err)
	}
	var secret models.ProjectSecret
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		created := models.ProjectSecret{ID: uuid.New(), ProjectID: projectID, Name: name}
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&created).Error; err != nil {
			return err
		}
		// Two writes at once must not get the same version.
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			First(&secret, "project_id = ? AND name = ?", projectID, name).Error
		if err != nil {
			return err
		}
		secret.Version++
		if err := tx.Model(&secret).Update("version", secret.Version).Error; err != nil {
			return err
		}
		return tx.Create(&models.ProjectSecretVersion{
			SecretID: secret.ID, Version: secret.Version, ValueEncrypted: encrypted,
		}).Error
	})
	if err != nil {
		return 0, fmt.Errorf("save secret %q: %w", name, err)
	}
	return secret.Version, nil
}

// List returns the secrets of a project and the services that use them.
func (s *Store) List(ctx context.Context, projectID string) ([]SecretInfo, error) {
	var secrets []models.ProjectSecret
	db := s.db.WithContext(ctx)
	if err := db.Where("project_id = ?", projectID).Order("name").Find(&secrets).Error; err != nil {
		return nil, fmt.Errorf("list secrets: %w", err)
	}
	services, err := s.services(ctx, projectID)
	if err != nil {
		return nil, err
	}
	list := make([]SecretInfo, len(secrets))
	for i, sec := range secrets {
		list[i] = SecretInfo{Name: sec.Name, Version: sec.Version, UpdatedAt: sec.UpdatedAt, Services: []SecretUser{}}
		for _, svc := range services {
			pinned, ok := svc.SecretVersions[sec.Name]
			if ok || refers(svc, sec.Name) {
				list[i].Services = append(list[i].Services, SecretUser{
					ID: svc.ID.String(), Name: svc.Name, Outdated: ok && pinned < sec.Version,
				})
			}
		}
	}
	return list, nil
}

// Delete removes a secret that no service refers to.
func (s *Store) Delete(ctx context.Context, projectID, name string) error {
	services, err := s.services(ctx, projectID)
	if err != nil {
		return err
	}
	var users []string
	for _, svc := range services {
		if _, pinned := svc.SecretVersions[name]; pinned || refers(svc, name) {
			users = append(users, svc.Name)
		}
	}
	if len(users) > 0 {
		return fmt.Errorf("%w by %s", ErrInUse, strings.Join(users, ", "))
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var secret models.ProjectSecret
		if err := tx.First(&secret, "project_id = ? AND name = ?", projectID, name).Error; err != nil {
			return err
		}
		if err := tx.Delete(&models.ProjectSecretVersion{}, "secret_id = ?", secret.ID).Error; err != nil {
			return err
		}
		return tx.Delete(&secret).Error
	})
}

// DeleteProject removes every secret of a project that goes away.
func DeleteProject(tx *gorm.DB, projectID string) error {
	ids := tx.Model(&models.ProjectSecret{}).Select("id").Where("project_id = ?", projectID)
	if err := tx.Delete(&models.ProjectSecretVersion{}, "secret_id IN (?)", ids).Error; err != nil {
		return err
	}
	return tx.Delete(&models.ProjectSecret{}, "project_id = ?", projectID).Error
}

// Fill puts the values of the secrets into resolved and returns the versions it
// took: the newest ones for a deploy. With pinned it takes those the service
// runs with, so that a heal or a new replica does not get a newer value early.
func (s *Store) Fill(
	ctx context.Context, svc *models.Service, resolved *manifest.ResolvedManifest, pinned bool,
) (map[string]int, error) {
	names := manifest.SecretNames(resolved.Container.Env)
	if len(names) == 0 {
		return nil, nil
	}
	versions := make(map[string]int, len(names))
	values := make(map[string]string, len(names))
	unpinned := false
	for _, name := range names {
		var secret models.ProjectSecret
		err := s.db.WithContext(ctx).First(&secret, "project_id = ? AND name = ?", svc.ProjectID, name).Error
		if errors.Is(err, gorm.ErrRecordNotFound) || svc.ProjectID == "" {
			return nil, fmt.Errorf("%w: the project has no secret %q", ErrMissing, name)
		}
		if err != nil {
			return nil, fmt.Errorf("load secret %q: %w", name, err)
		}
		version := secret.Version
		if pinned {
			if v, ok := svc.SecretVersions[name]; ok {
				version = v
			} else {
				unpinned = true
			}
		}
		var stored models.ProjectSecretVersion
		if err := s.db.WithContext(ctx).First(&stored, "secret_id = ? AND version = ?", secret.ID, version).Error; err != nil {
			return nil, fmt.Errorf("load version %d of secret %q: %w", version, name, err)
		}
		if values[name], err = crypto.DecryptString(s.key, stored.ValueEncrypted); err != nil {
			return nil, fmt.Errorf("decrypt secret %q: %w", name, err)
		}
		versions[name] = version
	}
	resolved.Container.Secrets = values
	// A service that never started with one of them keeps what it gets now.
	if unpinned {
		if err := s.Pin(ctx, svc, versions); err != nil {
			return nil, err
		}
	}
	return versions, nil
}

// Pin records the versions the containers of a service run with.
func (s *Store) Pin(ctx context.Context, svc *models.Service, versions map[string]int) error {
	if s == nil || maps.Equal(versions, svc.SecretVersions) {
		return nil
	}
	svc.SecretVersions = versions
	err := s.db.WithContext(context.WithoutCancel(ctx)).Model(&models.Service{}).
		Where("id = ?", svc.ID).Select("SecretVersions").Updates(&models.Service{SecretVersions: versions}).Error
	if err != nil {
		return fmt.Errorf("save secret versions of %q: %w", svc.Name, err)
	}
	return nil
}

func (s *Store) services(ctx context.Context, projectID string) ([]models.Service, error) {
	var services []models.Service
	err := s.db.WithContext(ctx).Where("project_id = ?", projectID).Order("name").Find(&services).Error
	if err != nil {
		return nil, fmt.Errorf("list services: %w", err)
	}
	return services, nil
}

// refers reports whether the manifest of a service names the secret.
func refers(svc models.Service, name string) bool {
	var raw manifest.ServiceManifest
	if json.Unmarshal([]byte(svc.ManifestJSON), &raw) != nil {
		return false
	}
	return slices.Contains(manifest.SecretNames(raw.Spec.Container.Env), name)
}
