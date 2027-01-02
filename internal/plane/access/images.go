package access

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/models"
	"github.com/codifystudios/tidefly/internal/plane/nodes"
)

// Images lists those of Tidefly on the plane that the scope may see: the ones
// its containers use, and for administrators also the ones Tidefly pulled or
// built.
func (s *Store) Images(ctx context.Context, rt runtime.Runtime, scope Scope) ([]runtime.Image, error) {
	images, err := rt.ListImages(ctx)
	if err != nil {
		return nil, fmt.Errorf("list images: %w", err)
	}
	containers, err := rt.ListContainers(ctx, true)
	if err != nil {
		return nil, fmt.Errorf("list containers: %w", err)
	}
	used := map[string]bool{}
	for _, c := range containers {
		if scope.Container(c.Labels, c.Networks) {
			used[nodes.ImageRef(c.Image)] = true
		}
	}
	var loaded []models.LoadedImage
	if scope.Admin {
		if err := s.db.WithContext(ctx).Where("worker_id = ?", "").Find(&loaded).Error; err != nil {
			return nil, fmt.Errorf("load images: %w", err)
		}
	}
	return slices.DeleteFunc(images, func(img runtime.Image) bool {
		return !slices.ContainsFunc(img.Tags, func(tag string) bool {
			ref := nodes.ImageRef(tag)
			return used[ref] || slices.ContainsFunc(loaded, func(l models.LoadedImage) bool {
				return l.Ref == ref && SameImage(l.ImageID, img.ID)
			})
		})
	}), nil
}

// ForgetImage drops the record of a deleted image of the plane.
func (s *Store) ForgetImage(ctx context.Context, img runtime.Image) error {
	refs := make([]string, len(img.Tags))
	for i, tag := range img.Tags {
		refs[i] = nodes.ImageRef(tag)
	}
	if err := s.db.WithContext(ctx).Where("worker_id = ? AND ref IN ?", "", refs).
		Delete(&models.LoadedImage{}).Error; err != nil {
		return fmt.Errorf("forget image: %w", err)
	}
	return nil
}

// SameImage compares two IDs of which one may be shortened.
func SameImage(a, b string) bool {
	a, b = strings.TrimPrefix(a, "sha256:"), strings.TrimPrefix(b, "sha256:")
	return a != "" && b != "" && (strings.HasPrefix(a, b) || strings.HasPrefix(b, a))
}
