package git

import (
	"context"

	"github.com/codifystudios/tidefly/internal/plane/middleware"
	"github.com/codifystudios/tidefly/internal/plane/models"
	"github.com/codifystudios/tidefly/internal/plane/platform/eventbus"
	"github.com/codifystudios/tidefly/internal/plane/platform/logger"
	"gorm.io/gorm"
)

type Handler struct {
	svc   *Service
	store *Store
	log   *logger.Logger
	bus   *eventbus.Bus
}

func NewHandler(svc *Service, db *gorm.DB, log *logger.Logger, bus *eventbus.Bus) *Handler {
	return &Handler{
		svc:   svc,
		store: NewStore(db),
		log:   log,
		bus:   bus,
	}
}

func currentUser(ctx context.Context) *models.User {
	claims := middleware.UserFromHumaCtx(ctx)
	if claims == nil {
		return nil
	}
	return &models.User{
		ID:   claims.UserID,
		Role: models.UserRole(claims.Role),
	}
}
