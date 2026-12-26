package admin

import (
	"github.com/codifystudios/tidefly/internal/plane/notification"
	"github.com/codifystudios/tidefly/internal/plane/platform/logger"
	"gorm.io/gorm"
)

type Handler struct {
	users    *UserService
	settings *SettingsService
	notifier *notification.Notifier
	log      *logger.Logger
}

func NewHandler(db *gorm.DB, log *logger.Logger, notifier *notification.Notifier) *Handler {
	store := NewStore(db)
	return &Handler{
		users:    NewUserService(store),
		settings: NewSettingsService(store),
		notifier: notifier,
		log:      log,
	}
}
