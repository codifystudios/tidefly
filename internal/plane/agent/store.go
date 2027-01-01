package agent

import (
	"fmt"

	"gorm.io/gorm"

	"github.com/codifystudios/tidefly/internal/plane/models"
)

type Store struct {
	db *gorm.DB
}

func NewStore(db *gorm.DB) *Store {
	return &Store{db: db}
}

func (s *Store) Find(id string) (*models.WorkerNode, bool) {
	var w models.WorkerNode
	if err := s.db.Where("id = ?", id).First(&w).Error; err != nil {
		return nil, false
	}
	return &w, true
}

// Removed says whether the worker was deleted for good.
func (s *Store) Removed(id string) bool {
	var n int64
	err := s.db.Unscoped().Model(&models.WorkerNode{}).
		Where("id = ? AND deleted_at IS NOT NULL", id).Count(&n).Error
	return err == nil && n > 0
}

// Save overwrites a worker that registers again.
func (s *Store) Save(w *models.WorkerNode) error {
	if err := s.db.Save(w).Error; err != nil {
		return fmt.Errorf("save worker: %w", err)
	}
	return nil
}

func (s *Store) Create(w *models.WorkerNode) error {
	if err := s.db.Create(w).Error; err != nil {
		return fmt.Errorf("create worker: %w", err)
	}
	return nil
}

func (s *Store) FindActive(id string) (*models.WorkerNode, error) {
	var w models.WorkerNode
	if err := s.db.Where("id = ? AND status != ?", id, models.WorkerStatusRevoked).
		First(&w).Error; err != nil {
		return nil, fmt.Errorf("worker not found: %w", err)
	}
	return &w, nil
}

func (s *Store) FindRevoked(id string) (*models.WorkerNode, error) {
	var w models.WorkerNode
	if err := s.db.Where("id = ? AND status = ?", id, models.WorkerStatusRevoked).
		First(&w).Error; err != nil {
		return nil, fmt.Errorf("worker not found or not revoked: %w", err)
	}
	return &w, nil
}

func (s *Store) List() ([]models.WorkerNode, error) {
	var workers []models.WorkerNode
	if err := s.db.Order("created_at DESC").Find(&workers).Error; err != nil {
		return nil, fmt.Errorf("list workers: %w", err)
	}
	return workers, nil
}

func (s *Store) Revoke(id string) error {
	if err := s.forgetImages(id); err != nil {
		return err
	}
	return s.db.Model(&models.WorkerNode{}).
		Where("id = ?", id).
		Update("status", models.WorkerStatusRevoked).Error
}

func (s *Store) Delete(w *models.WorkerNode) error {
	if err := s.forgetImages(w.ID); err != nil {
		return err
	}
	return s.db.Delete(w).Error
}

// forgetImages drops the images recorded for a worker that does not come back.
func (s *Store) forgetImages(workerID string) error {
	return s.db.Delete(&models.LoadedImage{}, "worker_id = ?", workerID).Error
}
