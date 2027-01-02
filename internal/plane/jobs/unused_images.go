package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/codifystudios/tidefly/internal/plane/access"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/manifest"
	"github.com/codifystudios/tidefly/internal/plane/models"
	"github.com/codifystudios/tidefly/internal/plane/nodes"
)

// removeUnusedImages removes the images Tidefly loaded onto a server that
// nothing has used since before cutoff.
func removeUnusedImages(
	ctx context.Context, db *gorm.DB, rt runtime.Runtime, workerID string, cutoff time.Time,
) (int, error) {
	var loaded []models.LoadedImage
	if err := db.WithContext(ctx).Where("worker_id = ? AND ref <> image_id", workerID).Find(&loaded).Error; err != nil {
		return 0, fmt.Errorf("list loaded images: %w", err)
	}
	if len(loaded) == 0 {
		return 0, nil
	}
	// Without the whole picture nothing is removed.
	used, err := usedImages(ctx, db, rt, workerID)
	if err != nil {
		return 0, err
	}
	removed := 0
	var failed []error
	for i := range loaded {
		ok, err := removeIfUnused(ctx, db, rt, &loaded[i], used, cutoff)
		if ok {
			removed++
		}
		if err != nil {
			failed = append(failed, fmt.Errorf("image %q: %w", loaded[i].Ref, err))
		}
	}
	return removed, errors.Join(failed...)
}

func removeIfUnused(
	ctx context.Context, db *gorm.DB, rt runtime.Runtime, image *models.LoadedImage,
	used map[string]bool, cutoff time.Time,
) (bool, error) {
	// The key is spelled out: gorm leaves the empty worker of the plane out.
	row := func() *gorm.DB {
		return db.WithContext(ctx).Model(&models.LoadedImage{}).
			Where("worker_id = ? AND ref = ? AND image_id = ?", image.WorkerID, image.Ref, image.ImageID)
	}
	switch {
	case used[image.Ref]:
		return false, row().Update("unused_since", nil).Error
	case image.UnusedSince == nil:
		return false, row().Update("unused_since", time.Now()).Error
	case image.UnusedSince.After(cutoff):
		return false, nil
	}
	id, err := rt.ImageID(ctx, image.Ref)
	if err != nil {
		return false, err
	}
	// Gone, or the tag now names an image someone else put there.
	if id != image.ImageID {
		return false, row().Delete(&models.LoadedImage{}).Error
	}
	// A container under another name of the image keeps it too.
	if used[id] {
		return false, row().Update("unused_since", nil).Error
	}
	// A deploy may have taken the image up again since it was read.
	var unused int64
	if err := row().Where("unused_since <= ?", cutoff).Count(&unused).Error; err != nil || unused == 0 {
		return false, err
	}
	if err := rt.DeleteImage(ctx, image.Ref, false); err != nil {
		return false, err
	}
	return true, row().Delete(&models.LoadedImage{}).Error
}

// usedImages names what the services and containers of a server use: every
// service whatever its status, and every container, also those of others.
func usedImages(ctx context.Context, db *gorm.DB, rt runtime.Runtime, workerID string) (map[string]bool, error) {
	var services []models.Service
	err := db.WithContext(ctx).Where("manifest_service = ? AND coalesce(worker_id, '') = ? AND manifest_json <> ''", true, workerID).
		Find(&services).Error
	if err != nil {
		return nil, fmt.Errorf("list services: %w", err)
	}
	used := map[string]bool{}
	for _, svc := range services {
		var m manifest.ServiceManifest
		if err := json.Unmarshal([]byte(svc.ManifestJSON), &m); err != nil {
			return nil, fmt.Errorf("manifest of %q: %w", svc.Name, err)
		}
		if m.Spec.Container.Build != nil {
			used[nodes.ImageRef(manifest.BuildTag(m.Metadata.Name))] = true
			used[nodes.ImageRef(manifest.BuildTag(svc.Name))] = true
		}
		if m.Spec.Container.Image != "" {
			used[nodes.ImageRef(m.Spec.Container.Image)] = true
		}
	}
	containers, err := rt.ListAllContainers(ctx)
	if err != nil {
		return nil, fmt.Errorf("list containers: %w", err)
	}
	for _, c := range containers {
		// Podman has containers without an image, such as the one of a pod.
		if c.Image == "" {
			continue
		}
		used[nodes.ImageRef(c.Image)] = true
		id, err := rt.ImageID(ctx, c.Image)
		if err != nil {
			return nil, err
		}
		used[id] = true
	}
	return used, nil
}

// removeReplacedImages removes the images that lost their tag to a newer pull
// or build of Tidefly before cutoff. Other untagged images are not its to remove.
func removeReplacedImages(
	ctx context.Context, db *gorm.DB, rt runtime.Runtime, workerID string, cutoff time.Time,
) (int, error) {
	var replaced []models.LoadedImage
	if err := db.WithContext(ctx).Where("worker_id = ? AND ref = image_id AND unused_since <= ?", workerID, cutoff).
		Find(&replaced).Error; err != nil {
		return 0, fmt.Errorf("list replaced images: %w", err)
	}
	if len(replaced) == 0 {
		return 0, nil
	}
	tagged, err := rt.ListImages(ctx)
	if err != nil {
		return 0, fmt.Errorf("list images: %w", err)
	}
	removed := 0
	var failed []error
	for _, image := range replaced {
		// Someone gave it a name again, so it stays.
		named := slices.ContainsFunc(tagged, func(i runtime.Image) bool { return access.SameImage(i.ID, image.ImageID) })
		if !named {
			switch err := rt.DeleteImage(ctx, image.ImageID, false); {
			case err == nil:
				removed++
			case inUse(err):
				continue
			case !gone(err):
				failed = append(failed, fmt.Errorf("image %q: %w", image.ImageID, err))
				continue
			}
		}
		// The key is spelled out: gorm leaves the empty worker of the plane out.
		if err := db.WithContext(ctx).Where("worker_id = ? AND ref = ?", workerID, image.Ref).
			Delete(&models.LoadedImage{}).Error; err != nil {
			failed = append(failed, err)
		}
	}
	return removed, errors.Join(failed...)
}

// The runtimes, and the workers that pass their errors on, only tell by text.
func inUse(err error) bool {
	text := strings.ToLower(err.Error())
	return strings.Contains(text, "in use") || strings.Contains(text, "being used") ||
		strings.Contains(text, "dependent child") || strings.Contains(text, "status 409")
}

func gone(err error) bool {
	text := strings.ToLower(err.Error())
	return strings.Contains(text, "no such image") || strings.Contains(text, "image not known")
}
