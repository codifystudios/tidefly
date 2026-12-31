package log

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

type appLogQuery struct {
	Limit     int
	Offset    int
	Level     string
	Component string
}

type auditLogQuery struct {
	Limit  int
	Offset int
	UserID string
	Action string
	// Success is "true", "false" or empty for both.
	Success string
}

type pagedAppLogs struct {
	Logs  []models.AppLog
	Total int64
}

type pagedAuditLogs struct {
	Logs  []models.AuditLog
	Total int64
}

func (s *Store) listAppLogs(q appLogQuery) (pagedAppLogs, error) {
	query := s.db.Model(&models.AppLog{})
	if q.Level != "" {
		query = query.Where("level = ?", q.Level)
	}
	if q.Component != "" {
		query = query.Where("component = ?", q.Component)
	}
	var out pagedAppLogs
	if err := page(query, q.Limit, q.Offset, &out.Logs, &out.Total); err != nil {
		return pagedAppLogs{}, fmt.Errorf("list app logs: %w", err)
	}
	return out, nil
}

func (s *Store) listAuditLogs(q auditLogQuery) (pagedAuditLogs, error) {
	query := s.db.Model(&models.AuditLog{})
	if q.UserID != "" {
		query = query.Where("user_id = ?", q.UserID)
	}
	if q.Action != "" {
		query = query.Where("action = ?", q.Action)
	}
	if q.Success != "" {
		query = query.Where("success = ?", q.Success == "true")
	}
	var out pagedAuditLogs
	if err := page(query, q.Limit, q.Offset, &out.Logs, &out.Total); err != nil {
		return pagedAuditLogs{}, fmt.Errorf("list audit logs: %w", err)
	}
	return out, nil
}

// page counts all rows the query matches and reads the newest ones of a page.
func page(query *gorm.DB, limit, offset int, rows any, total *int64) error {
	// A new session keeps the count from changing the query it is read with.
	query = query.Session(&gorm.Session{})
	if err := query.Count(total).Error; err != nil {
		return err
	}
	return query.Order("created_at DESC").Limit(limit).Offset(offset).Find(rows).Error
}

func (s *Store) latestAppLogID() uint {
	var latest models.AppLog
	if err := s.db.Order("id DESC").First(&latest).Error; err == nil {
		return latest.ID
	}
	return 0
}

func (s *Store) pollAppLogs(lastID uint, level, component string) ([]models.AppLog, error) {
	query := s.db.Model(&models.AppLog{}).Where("id > ?", lastID).Order("id ASC")
	if level != "" {
		query = query.Where("level = ?", level)
	}
	if component != "" {
		query = query.Where("component = ?", component)
	}
	var logs []models.AppLog
	if err := query.Find(&logs).Error; err != nil {
		return nil, err
	}
	return logs, nil
}
