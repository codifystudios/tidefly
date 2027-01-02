package project

import (
	"context"
	"fmt"

	"gorm.io/gorm"

	"github.com/codifystudios/tidefly/internal/plane/models"
	"github.com/codifystudios/tidefly/internal/plane/secret"
)

type UpdateFields struct {
	Name        string
	Description string
	Color       string
}

type Service struct {
	db *gorm.DB
}

func NewService(db *gorm.DB) *Service {
	return &Service{db: db}
}

func (s *Service) List() ([]models.Project, error) {
	var list []models.Project
	if err := s.db.Order("created_at desc").Find(&list).Error; err != nil {
		return nil, fmt.Errorf("list projects: %w", err)
	}
	return list, nil
}

func (s *Service) ListForUser(userID string, isAdmin bool) ([]models.Project, error) {
	if isAdmin {
		return s.List()
	}
	var list []models.Project
	if err := s.db.
		Joins("JOIN project_members ON project_members.project_id = projects.id").
		Where("project_members.user_id = ?", userID).
		Order("projects.created_at desc").
		Find(&list).Error; err != nil {
		return nil, fmt.Errorf("list projects for user: %w", err)
	}
	return list, nil
}

func (s *Service) GetByID(id string) (models.Project, error) {
	var p models.Project
	if err := s.db.First(&p, "id = ?", id).Error; err != nil {
		return models.Project{}, fmt.Errorf("project not found: %w", err)
	}
	return p, nil
}

func (s *Service) Create(p *models.Project) error {
	return s.db.Create(p).Error
}

func (s *Service) Update(p *models.Project, fields UpdateFields) ([]string, error) {
	updates := map[string]any{}
	var changes []string
	if fields.Name != "" && fields.Name != p.Name {
		updates["name"] = fields.Name
		changes = append(changes, fmt.Sprintf("name:%q→%q", p.Name, fields.Name))
	}
	if fields.Description != "" && fields.Description != p.Description {
		updates["description"] = fields.Description
		changes = append(changes, "description updated")
	}
	if fields.Color != "" && fields.Color != p.Color {
		updates["color"] = fields.Color
		changes = append(changes, fmt.Sprintf("color:%s→%s", p.Color, fields.Color))
	}
	if err := s.db.Model(p).Updates(updates).Error; err != nil {
		return changes, fmt.Errorf("update project: %w", err)
	}
	return changes, nil
}

// HasServices reports whether services are deployed in the project.
func (s *Service) HasServices(ctx context.Context, id string) (bool, error) {
	var n int64
	err := s.db.WithContext(ctx).Model(&models.Service{}).Where("project_id = ?", id).Count(&n).Error
	return n > 0, err
}

func (s *Service) Delete(p *models.Project) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := secret.DeleteProject(tx, p.ID); err != nil {
			return err
		}
		return tx.Delete(p).Error
	})
}

// HasWorker reports whether a worker exists and was not revoked.
func (s *Service) HasWorker(ctx context.Context, id string) (bool, error) {
	var n int64
	err := s.db.WithContext(ctx).Model(&models.WorkerNode{}).
		Where("id = ? AND status <> ?", id, models.WorkerStatusRevoked).Count(&n).Error
	return n > 0, err
}

// Move changes the server of a project, unless it has services.
func (s *Service) Move(ctx context.Context, id, workerID string) (bool, error) {
	res := s.db.WithContext(ctx).Model(&models.Project{}).
		Where("id = ? AND NOT EXISTS (SELECT 1 FROM services WHERE project_id = ?)", id, id).
		Update("worker_id", workerID)
	if res.Error != nil {
		return false, fmt.Errorf("move project %q: %w", id, res.Error)
	}
	return res.RowsAffected > 0, nil
}
