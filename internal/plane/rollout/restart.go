package rollout

import (
	"context"
	"fmt"

	"gorm.io/gorm"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/manifest"
	"github.com/codifystudios/tidefly/internal/plane/models"
)

// Restart restarts the containers one after another, each once the one before
// is ready. It stops at the first that does not get there.
func Restart(
	ctx context.Context, db *gorm.DB, rt runtime.Runtime, svc *models.Service, containers []runtime.Container,
) error {
	for _, c := range containers {
		if err := rt.RestartContainer(ctx, c.ID, runtime.StopOptions{}); err != nil {
			return fmt.Errorf("restart %q: %w", c.Name, err)
		}
		if err := manifest.AwaitReady(ctx, rt, c.ID); err != nil {
			return err
		}
		// A worker may publish a restarted container on another port.
		list, err := rt.ListContainers(ctx, true)
		if err != nil {
			return fmt.Errorf("list containers: %w", err)
		}
		if err := manifest.SavePorts(ctx, db, svc, list); err != nil {
			return err
		}
	}
	return nil
}
