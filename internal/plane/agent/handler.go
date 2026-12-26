package agent

import (
	"github.com/codifystudios/tidefly/internal/plane/platform/ca"
	"github.com/codifystudios/tidefly/internal/plane/platform/eventbus"
	"github.com/codifystudios/tidefly/internal/plane/platform/logger"
	"gorm.io/gorm"
)

type Handler struct {
	svc         *Service
	agentClient *Client
	bus         *eventbus.Bus
	log         *logger.Logger
}

func NewHandler(db *gorm.DB, caService *ca.Service, agentClient *Client, bus *eventbus.Bus, log *logger.Logger) *Handler {
	return &Handler{
		svc:         NewService(NewStore(db), caService),
		agentClient: agentClient,
		bus:         bus,
		log:         log,
	}
}
