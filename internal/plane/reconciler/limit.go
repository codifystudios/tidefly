package reconciler

import (
	"context"
	"fmt"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/manifest"
	"github.com/codifystudios/tidefly/internal/plane/models"
)

// limited reports whether the restart limit of the service forbids replacing
// what is down: replacing a container would start the count anew. A service
// that gave up is marked failed, once.
func (r *Reconciler) limited(
	ctx context.Context, rt runtime.Runtime, svc *models.Service, resolved *manifest.ResolvedManifest,
	containers []runtime.Container,
) bool {
	limit := resolved.Scaling.MaxRestarts
	retrying, gaveUp := manifest.RestartLimit(ctx, rt, limit, containers)
	if !gaveUp {
		return retrying
	}
	reason := fmt.Sprintf("%s: the limit is %d", manifest.ErrGaveUp, limit)
	if svc.Status == models.ServiceStatusFailed && svc.LastError == reason {
		return true
	}
	first := svc.LastError != reason
	err := r.db.WithContext(ctx).Model(&models.Service{}).Where("id = ?", svc.ID).
		Updates(map[string]any{"status": models.ServiceStatusFailed, colLastError: reason}).Error
	if err != nil {
		r.log.Error("reconciler", fmt.Sprintf("mark %q failed", svc.Name), err)
		return true
	}
	svc.Status, svc.LastError = models.ServiceStatusFailed, reason
	if first {
		r.notify(ctx, svc.Name, models.SeverityError, fmt.Sprintf("service %q %s; redeploy it", svc.Name, reason))
	}
	return true
}
