package project

import (
	"github.com/codifystudios/tidefly/internal/plane/access"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/nodes"
	"github.com/codifystudios/tidefly/internal/plane/platform/logger"
	"github.com/codifystudios/tidefly/internal/plane/secret"
	"gorm.io/gorm"
)

type Handler struct {
	svc     *Service
	runtime runtime.Runtime
	nodes   *nodes.Nodes
	log     *logger.Logger
	access  *access.Store
	secrets *secret.Store
}

func NewHandler(db *gorm.DB, rt runtime.Runtime, n *nodes.Nodes, log *logger.Logger, secrets *secret.Store) *Handler {
	return &Handler{
		svc:     NewService(db),
		runtime: rt,
		nodes:   n,
		log:     log,
		access:  access.NewStore(db),
		secrets: secrets,
	}
}
