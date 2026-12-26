package dashboard

import (
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/notification"
	"github.com/codifystudios/tidefly/internal/plane/platform/logger"
	"github.com/codifystudios/tidefly/internal/plane/platform/metrics"
	"gorm.io/gorm"
)

type Handler struct {
	runtime  runtime.Runtime
	db       *gorm.DB
	log      *logger.Logger
	notifSvc *notification.Service
	metrics  *metrics.Registry
}

func NewHandler(rt runtime.Runtime, db *gorm.DB, log *logger.Logger, notifSvc *notification.Service, metricsReg *metrics.Registry) *Handler {
	return &Handler{
		runtime:  rt,
		db:       db,
		log:      log,
		notifSvc: notifSvc,
		metrics:  metricsReg,
	}
}
