package manifest

import (
	"github.com/codifystudios/tidefly/internal/plane/deploy"
	"github.com/codifystudios/tidefly/internal/plane/git"
	"github.com/codifystudios/tidefly/internal/plane/infra/ingress"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	applogger "github.com/codifystudios/tidefly/internal/plane/platform/logger"
	"github.com/codifystudios/tidefly/internal/plane/template"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
	"gorm.io/gorm"
)

type Handler struct {
	mgr        *Manager
	log        *applogger.Logger
	templateLd *template.Loader
}

func NewHandler(
	db *gorm.DB,
	deployer *deploy.Deployer,
	queue *river.Client[pgx.Tx],
	log *applogger.Logger,
	gitSvc *git.Service,
	templateLd *template.Loader,
	rt runtime.Runtime,
	ingressAdapter ingress.Adapter,
) *Handler {
	return &Handler{
		mgr:        NewManager(db, deployer, queue, log, gitSvc, rt, ingressAdapter),
		log:        log,
		templateLd: templateLd,
	}
}
