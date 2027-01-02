package nodes

import (
	"context"
	"io"
	"log/slog"
	"time"

	"github.com/distribution/reference"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/models"
)

// ImageRef writes a reference out in full, so that nginx and
// docker.io/library/nginx:latest are one.
func ImageRef(ref string) string {
	named, err := reference.ParseNormalizedNamed(ref)
	if err != nil {
		return ref
	}
	return reference.TagNameOnly(named).String()
}

// tracked records the images Tidefly loads onto a server, so that the cleanup
// can tell them from those that were there before.
type tracked struct {
	runtime.Runtime
	db       *gorm.DB
	workerID string
}

func (t tracked) PullImage(ctx context.Context, ref string) error {
	return t.loading(ctx, ref, func() error { return t.Runtime.PullImage(ctx, ref) })
}

func (t tracked) RefreshImage(ctx context.Context, ref string) error {
	return t.loading(ctx, ref, func() error { return t.Runtime.RefreshImage(ctx, ref) })
}

// CreateContainer pulls an image that is missing on its own.
func (t tracked) CreateContainer(ctx context.Context, spec runtime.ContainerSpec) error {
	return t.loading(ctx, spec.Image, func() error { return t.Runtime.CreateContainer(ctx, spec) })
}

func (t tracked) BuildImage(ctx context.Context, tag, dockerfile string, opts runtime.BuildOptions) error {
	if err := t.Runtime.BuildImage(ctx, tag, dockerfile, opts); err != nil {
		return err
	}
	t.built(ctx, tag)
	return nil
}

func (t tracked) BuildImageFromContext(
	ctx context.Context, tag string, opts runtime.BuildOptions, buildContext io.Reader,
) error {
	if err := t.Runtime.BuildImageFromContext(ctx, tag, opts, buildContext); err != nil {
		return err
	}
	t.built(ctx, tag)
	return nil
}

// loading records what load brought to the server. An image that was there
// before is someone else's, unless it is on record already. When that cannot be
// told, nothing is recorded and the image stays.
func (t tracked) loading(ctx context.Context, ref string, load func() error) error {
	before, errBefore := t.ImageID(ctx, ref)
	loadErr := load()
	if errBefore != nil {
		return loadErr
	}
	after, err := t.ImageID(context.WithoutCancel(ctx), ref)
	switch {
	case err != nil || after == "":
	case before == "":
		t.record(ctx, ref, after)
	default:
		update := t.db.WithContext(context.WithoutCancel(ctx)).Model(&models.LoadedImage{}).
			Where("worker_id = ? AND ref = ? AND image_id = ?", t.workerID, ImageRef(ref), before).
			Updates(map[string]any{"image_id": after, "unused_since": nil})
		t.saved(ref, update.Error)
		if update.RowsAffected > 0 && before != after {
			t.replaced(ctx, before)
		}
	}
	return loadErr
}

// built records an image of Tidefly's own namespace.
func (t tracked) built(ctx context.Context, tag string) {
	if id, err := t.ImageID(ctx, tag); err == nil && id != "" {
		t.record(ctx, tag, id)
	}
}

func (t tracked) record(ctx context.Context, ref, id string) {
	var before []string
	t.saved(ref, t.db.WithContext(context.WithoutCancel(ctx)).Model(&models.LoadedImage{}).
		Where("worker_id = ? AND ref = ?", t.workerID, ImageRef(ref)).Pluck("image_id", &before).Error)
	if len(before) > 0 && before[0] != id {
		t.replaced(ctx, before[0])
	}
	t.saved(ref, t.db.WithContext(context.WithoutCancel(ctx)).Clauses(clause.OnConflict{UpdateAll: true}).
		Create(&models.LoadedImage{WorkerID: t.workerID, Ref: ImageRef(ref), ImageID: id}).Error)
}

// replaced records an image that lost its tag to a newer one. Its ID stands in
// for the reference, and the cleanup may remove it.
func (t tracked) replaced(ctx context.Context, id string) {
	t.saved(id, t.db.WithContext(context.WithoutCancel(ctx)).Clauses(clause.OnConflict{DoNothing: true}).
		Create(&models.LoadedImage{WorkerID: t.workerID, Ref: id, ImageID: id, UnusedSince: new(time.Now())}).Error)
}

// saved reports a record that was not written. The deploy goes on, the image
// just stays for good.
func (t tracked) saved(ref string, err error) {
	if err != nil {
		slog.Warn("record loaded image", "ref", ref, "error", err)
	}
}
