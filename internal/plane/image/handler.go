package image

import (
	"context"
	"fmt"
	"slices"

	"github.com/codifystudios/tidefly/internal/plane/access"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/nodes"
	"github.com/codifystudios/tidefly/internal/plane/platform/eventbus"
	"github.com/danielgtaylor/huma/v2"
	"gorm.io/gorm"
)

type Handler struct {
	runtime runtime.Runtime
	bus     *eventbus.Bus
	access  *access.Store
}

func NewHandler(rt runtime.Runtime, db *gorm.DB, bus *eventbus.Bus) *Handler {
	return &Handler{runtime: rt, bus: bus, access: access.NewStore(db)}
}

// tagged reports whether ref names one of the tags, however either is written.
func tagged(tags []string, ref string) bool {
	full := nodes.ImageRef(ref)
	return slices.ContainsFunc(tags, func(tag string) bool { return nodes.ImageRef(tag) == full })
}

type imageContainerRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type listOutput struct {
	Body []runtime.Image
}

type deleteInput struct {
	ID    string `path:"id"`
	Force bool   `query:"force"`
}

type containersInput struct {
	ID string `path:"id"`
}

type containersOutput struct {
	Body []imageContainerRef
}

// list returns the images of Tidefly; members get those their containers run.
func (h *Handler) list(ctx context.Context, _ *struct{}) (*listOutput, error) {
	scope, err := h.access.Scope(ctx)
	if err != nil {
		return nil, err
	}
	list, err := h.access.Images(ctx, h.runtime, scope)
	if err != nil {
		return nil, err
	}
	return &listOutput{Body: list}, nil
}

// find resolves an ID or tag to an image the user sees.
func (h *Handler) find(ctx context.Context, ref string) (access.Scope, *runtime.Image, error) {
	scope, err := h.access.Scope(ctx)
	if err != nil {
		return scope, nil, err
	}
	images, err := h.access.Images(ctx, h.runtime, scope)
	if err != nil {
		return scope, nil, err
	}
	for i, img := range images {
		if slices.Contains(img.Tags, ref) || (len(ref) >= len(img.ID) && access.SameImage(img.ID, ref)) {
			return scope, &images[i], nil
		}
	}
	return scope, nil, nil
}

func (h *Handler) delete(ctx context.Context, input *deleteInput) (*struct{}, error) {
	_, img, err := h.find(ctx, input.ID)
	if err != nil {
		return nil, err
	}
	if img == nil {
		return nil, huma.Error404NotFound("image not found")
	}
	// A forced removal would take the containers of others with it.
	all, err := h.runtime.ListAllContainers(ctx)
	if err != nil {
		return nil, fmt.Errorf("list containers: %w", err)
	}
	if slices.ContainsFunc(all, func(c runtime.Container) bool {
		return !runtime.Owned(c.Labels) && (tagged(img.Tags, c.Image) || access.SameImage(c.Image, img.ID))
	}) {
		return nil, huma.Error409Conflict("the image is used outside Tidefly")
	}
	if err := h.runtime.DeleteImage(ctx, input.ID, input.Force); err != nil {
		return nil, fmt.Errorf("delete image: %w", err)
	}
	// A tag takes only itself along, an ID every tag of the image.
	gone := *img
	if slices.Contains(img.Tags, input.ID) {
		gone.Tags = []string{input.ID}
	}
	if err := h.access.ForgetImage(ctx, gone); err != nil {
		return nil, err
	}
	h.bus.Publish(eventbus.Event{
		Type:    eventbus.EventImageDeleted,
		Topic:   eventbus.TopicImages,
		Payload: eventbus.ImageDeletedPayload{ID: input.ID},
	})
	return nil, nil
}

func (h *Handler) containers(ctx context.Context, input *containersInput) (*containersOutput, error) {
	scope, img, err := h.find(ctx, input.ID)
	if err != nil {
		return nil, err
	}
	refs := make([]imageContainerRef, 0)
	if img == nil {
		return &containersOutput{Body: refs}, nil
	}
	cs, err := h.runtime.ListContainers(ctx, true)
	if err != nil {
		return nil, fmt.Errorf("list containers: %w", err)
	}
	for _, ct := range cs {
		if scope.Container(ct.Labels, ct.Networks) && tagged(img.Tags, ct.Image) {
			refs = append(refs, imageContainerRef{ID: ct.ID, Name: ct.Name})
		}
	}
	return &containersOutput{Body: refs}, nil
}
