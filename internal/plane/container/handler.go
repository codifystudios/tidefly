package container

import (
	"github.com/codifystudios/tidefly/internal/plane/access"
	"github.com/codifystudios/tidefly/internal/plane/nodes"
	"github.com/codifystudios/tidefly/internal/plane/platform/eventbus"
	"github.com/codifystudios/tidefly/internal/plane/platform/logger"
	"github.com/olahol/melody"
	"gorm.io/gorm"
)

type Handler struct {
	nodes   *nodes.Nodes
	store   *Store
	access  *access.Store
	db      *gorm.DB
	log     *logger.Logger
	bus     *eventbus.Bus
	execMel *melody.Melody
}

func NewHandler(
	n *nodes.Nodes,
	db *gorm.DB,
	log *logger.Logger,
	bus *eventbus.Bus,
) *Handler {
	m := melody.New()
	m.Config.MaxMessageSize = 32 * 1024
	h := &Handler{
		nodes:   n,
		store:   NewStore(db),
		access:  access.NewStore(db),
		db:      db,
		log:     log,
		bus:     bus,
		execMel: m,
	}
	h.setupExecHandlers()
	return h
}
