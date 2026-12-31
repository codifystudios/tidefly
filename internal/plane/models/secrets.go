package models

import (
	"time"

	"github.com/google/uuid"
)

// ProjectSecret is a value the services of a project can use in their
// environment.
type ProjectSecret struct {
	ID        uuid.UUID `gorm:"type:uuid;primaryKey"`
	ProjectID string    `gorm:"size:36;not null;uniqueIndex:idx_project_secret,priority:1"`
	Name      string    `gorm:"size:128;not null;uniqueIndex:idx_project_secret,priority:2"`
	// Version is the newest one. Older ones stay for the services that use them.
	Version   int `gorm:"not null"`
	CreatedAt time.Time
	UpdatedAt time.Time
}

// ProjectSecretVersion is one value of a secret.
type ProjectSecretVersion struct {
	SecretID       uuid.UUID `gorm:"type:uuid;primaryKey"`
	Version        int       `gorm:"primaryKey;autoIncrement:false"`
	ValueEncrypted string    `gorm:"type:text;not null"`
	CreatedAt      time.Time
}
