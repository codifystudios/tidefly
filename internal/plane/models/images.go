package models

import "time"

// LoadedImage is an image Tidefly itself pulled or built on a server. Only
// these may be removed once no service uses them.
type LoadedImage struct {
	// WorkerID is empty for the plane.
	WorkerID string `gorm:"type:varchar(64);primaryKey"`
	Ref      string `gorm:"type:text;primaryKey"`
	ImageID  string `gorm:"type:varchar(128);not null"`
	// UnusedSince is when the cleanup first found no use for it.
	UnusedSince *time.Time
}
