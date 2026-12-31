package jobs

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/riverqueue/river"
	"gorm.io/gorm"

	"github.com/codifystudios/tidefly/internal/plane/converter"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/manifest"
	"github.com/codifystudios/tidefly/internal/plane/models"
	"github.com/codifystudios/tidefly/internal/plane/rollout"
)

// rollout replaces the containers of a service with what resolved describes,
// by the strategy of the service.
func (h *ServiceWorkers) rollOut(ctx context.Context, svc *models.Service, resolved *manifest.ResolvedManifest) error {
	rt, err := h.runtimeOf(ctx, svc)
	if err != nil {
		return err
	}
	// The volume may have been assigned to another project since.
	err = CheckVolumes(ctx, h.db, rt, svc.ProjectID, resolved.Container.Volumes)
	if err == nil {
		err = ClaimVolumes(ctx, h.db, svc.ProjectID, resolved.Container.Volumes)
	}
	if err != nil {
		return err
	}
	// Before the build and before anything is removed: a missing secret leaves
	// the old containers alone.
	versions, err := h.env.Fill(ctx, svc, resolved, false)
	if err != nil {
		return err
	}
	if resolved.Build != nil {
		if err := h.rebuild(ctx, rt, svc, resolved.Build); err != nil {
			return err
		}
	}

	// The versions are recorded once containers run with them, not before.
	pin := func() error { return h.env.Pin(ctx, svc, versions) }
	if resolved.Scaling.Strategy != "blue-green" {
		return rollout.Recreate(ctx, h.db, rt, svc, resolved, pin)
	}
	if err := rollout.BlueGreen(ctx, h.db, rt, h.ingress, svc, resolved); err != nil {
		return err
	}
	return pin()
}

func (h *ServiceWorkers) rebuild(
	ctx context.Context, rt runtime.Runtime, svc *models.Service, build *manifest.ResolvedBuild,
) error {
	result := &converter.Result{
		BuildRequired: true, BuildTag: build.Tag, Target: build.Target, BuildArgs: build.BuildArgs,
	}
	if build.IsGit {
		token, err := GitToken(h.db, h.secrets, svc.GitIntegrationID)
		if err != nil {
			return err
		}
		tar, err := converter.BuildGitContext(build.GitURL, build.Branch, token, build.DockerfilePath)
		if err != nil {
			return fmt.Errorf("git clone: %w", err)
		}
		result.BuildContext, result.DockerfilePath = tar, build.DockerfilePath
	} else {
		result.InlineDockerfile = build.DockerfileInline
	}
	if err := h.buildImage(ctx, rt, result); err != nil {
		return fmt.Errorf("rebuild image: %w", err)
	}
	return nil
}

// releaseDomain gives up a domain claimed for a change that did not happen.
func (h *ServiceWorkers) releaseDomain(ctx context.Context, serviceID uuid.UUID, keep string) {
	if err := manifest.ReleaseDomains(context.WithoutCancel(ctx), h.db, serviceID, keep); err != nil {
		h.log.Warnw("jobs", "release domains", "service", serviceID, "error", err)
	}
}

// service loads the service of a job. One that was deleted cancels the job.
func (h *ServiceWorkers) service(id string) (models.Service, error) {
	var svc models.Service
	err := h.db.First(&svc, "id = ?", id).Error
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		return svc, river.JobCancel(fmt.Errorf("service %q is gone: %w", id, err))
	case err != nil:
		return svc, fmt.Errorf("load service %q: %w", id, err)
	}
	return svc, nil
}

// refresh fetches what the registry has under the image name now.
func (h *ServiceWorkers) refresh(ctx context.Context, svc *models.Service, image string) error {
	rt, err := h.runtimeOf(ctx, svc)
	if err != nil {
		return err
	}
	return rt.RefreshImage(ctx, image)
}
