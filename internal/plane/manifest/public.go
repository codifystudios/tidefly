package manifest

import (
	"context"
	"strings"

	"gorm.io/gorm"

	"github.com/codifystudios/tidefly/internal/plane/models"
)

// TCPOnWorker says why a tcp service cannot be exposed from a worker.
const TCPOnWorker = "a tcp service cannot be exposed from a worker: the way there is not encrypted yet"

// BaseDomain gives the domain under which services get names, or "".
type BaseDomain func(context.Context) string

// name returns the domain of a service that is exposed without one.
func (d BaseDomain) name(ctx context.Context, service string) string {
	if d == nil || service == "" {
		return ""
	}
	base := d(ctx)
	if base == "" {
		return ""
	}
	return strings.ToLower(service) + "." + base
}

// onWorker says whether the project is pinned to a worker.
func onWorker(ctx context.Context, db *gorm.DB, projectID string) bool {
	var p models.Project
	return projectID != "" && db.WithContext(ctx).First(&p, "id = ?", projectID).Error == nil &&
		p.WorkerID != nil && *p.WorkerID != ""
}
