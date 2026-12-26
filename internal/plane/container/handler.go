package container

import (
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/platform/eventbus"
	"github.com/codifystudios/tidefly/internal/plane/platform/logger"
	"github.com/olahol/melody"
	"gorm.io/gorm"
)

type Handler struct {
	runtime runtime.Runtime
	store   *Store
	access  *accessService
	db      *gorm.DB
	log     *logger.Logger
	bus     *eventbus.Bus
	execMel *melody.Melody
}

func NewHandler(
	rt runtime.Runtime,
	db *gorm.DB,
	log *logger.Logger,
	bus *eventbus.Bus,
) *Handler {
	m := melody.New()
	m.Config.MaxMessageSize = 32 * 1024
	h := &Handler{
		runtime: rt,
		store:   NewStore(db),
		access:  newAccessService(db),
		db:      db,
		log:     log,
		bus:     bus,
		execMel: m,
	}
	h.setupExecHandlers()
	return h
}
