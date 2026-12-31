package manifest

import (
	"github.com/codifystudios/tidefly/internal/plane/git"
	"github.com/codifystudios/tidefly/internal/plane/infra/ingress"
	applogger "github.com/codifystudios/tidefly/internal/plane/platform/logger"
	"github.com/codifystudios/tidefly/internal/plane/template"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
	"gorm.io/gorm"
)

type Handler struct {
	mgr          *Manager
	db           *gorm.DB
	integrations *git.Store
	log          *applogger.Logger
	templateLd   *template.Loader
	baseDomain   BaseDomain
	hidden       ClientsHidden
	databases    Databases
}

// HideClients tells the handler when the proxy cannot see client addresses.
func (h *Handler) HideClients(hidden ClientsHidden) { h.hidden = hidden }

// ReachDatabases lets the handler open databases.
func (h *Handler) ReachDatabases(d Databases) { h.databases = d }

func NewHandler(
	db *gorm.DB,
	queue *river.Client[pgx.Tx],
	log *applogger.Logger,
	gitSvc *git.Service,
	templateLd *template.Loader,
	n Nodes,
	ingressAdapter ingress.Adapter,
	baseDomain BaseDomain,
) *Handler {
	return &Handler{
		mgr:          NewManager(db, queue, log, gitSvc, n, ingressAdapter),
		db:           db,
		integrations: git.NewStore(db),
		log:          log,
		templateLd:   templateLd,
		baseDomain:   baseDomain,
	}
}
