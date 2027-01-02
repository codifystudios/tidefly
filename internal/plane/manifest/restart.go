package manifest

import (
	"context"
	"encoding/json"
	"fmt"

	"gorm.io/gorm"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/models"
)

// onFailure restarts a container only when it fails.
const onFailure = "on-failure"

// Up counts the containers of a service that did not exit.
func Up(containers []runtime.Container, service string) int {
	n := 0
	for _, c := range containers {
		if c.Labels["tidefly.service"] == service && !runtime.NeedsRestart(c.Status) {
			n++
		}
	}
	return n
}

// LeftDown reports whether the restart policy of the service forbids replacing
// containers that exited: never, or on-failure when all of them ended cleanly. A
// service with a domain does not finish: a reboot of its server ends it cleanly
// too, and it has to come back.
// A running service of which nothing is up has then finished and is marked
// stopped, so that a pruned container is no crash.
func LeftDown(ctx context.Context, db *gorm.DB, svc *models.Service, up int, clean bool) (bool, error) {
	var m ServiceManifest
	if err := json.Unmarshal([]byte(svc.ManifestJSON), &m); err != nil {
		return false, fmt.Errorf("manifest of %q: %w", svc.Name, err)
	}
	if m.Spec.Scaling == nil {
		return false, nil
	}
	served := m.Spec.Expose != nil && m.Spec.Expose.Domain != ""
	if p := m.Spec.Scaling.Restart; p != "never" && (p != onFailure || up > 0 || !clean || served) {
		return false, nil
	}
	if up > 0 {
		return true, nil
	}
	err := db.WithContext(ctx).Model(&models.Service{}).
		Where("id = ? AND status = ?", svc.ID, models.ServiceStatusRunning).
		Update("status", models.ServiceStatusStopped).Error
	if err != nil {
		return true, fmt.Errorf("mark %q finished: %w", svc.Name, err)
	}
	return true, nil
}

// EndedCleanly reports whether the service has containers and all of them
// exited with code 0.
func EndedCleanly(ctx context.Context, rt runtime.Runtime, containers []runtime.Container) bool {
	for _, c := range containers {
		details, err := rt.GetContainer(ctx, c.ID)
		if err != nil || c.Status != runtime.StatusExited || details.ExitCode != 0 {
			return false
		}
	}
	return len(containers) > 0
}
