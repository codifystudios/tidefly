package image

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/codifystudios/tidefly/internal/plane/access"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/nodes"
	"github.com/codifystudios/tidefly/internal/plane/platform/eventbus"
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

// list returns the images; members get those their containers run.
func (h *Handler) list(ctx context.Context, _ *struct{}) (*listOutput, error) {
	list, err := h.runtime.ListImages(ctx)
	if err != nil {
		return nil, fmt.Errorf("list images: %w", err)
	}
	scope, err := h.access.Scope(ctx)
	if err != nil {
		return nil, err
	}
	if scope.Admin {
		return &listOutput{Body: list}, nil
	}
	cs, err := h.runtime.ListContainers(ctx, true)
	if err != nil {
		return nil, fmt.Errorf("list containers: %w", err)
	}
	var used []string
	for _, c := range cs {
		if scope.Container(c.Labels, c.Networks) {
			used = append(used, c.Image)
		}
	}
	list = slices.DeleteFunc(list, func(img runtime.Image) bool {
		return !slices.ContainsFunc(used, func(ref string) bool { return tagged(img.Tags, ref) })
	})
	return &listOutput{Body: list}, nil
}

func (h *Handler) delete(ctx context.Context, input *deleteInput) (*struct{}, error) {
	if err := h.runtime.DeleteImage(ctx, input.ID, input.Force); err != nil {
		return nil, fmt.Errorf("delete image: %w", err)
	}
	h.bus.Publish(eventbus.Event{
		Type:    eventbus.EventImageDeleted,
		Topic:   eventbus.TopicImages,
		Payload: eventbus.ImageDeletedPayload{ID: input.ID},
	})
	return nil, nil
}

func (h *Handler) containers(ctx context.Context, input *containersInput) (*containersOutput, error) {
	scope, err := h.access.Scope(ctx)
	if err != nil {
		return nil, err
	}
	images, err := h.runtime.ListImages(ctx)
	if err != nil {
		return nil, fmt.Errorf("list images: %w", err)
	}
	var matchedTags []string
outer:
	for _, img := range images {
		if img.ID == input.ID || strings.HasPrefix(img.ID, input.ID) {
			matchedTags = img.Tags
			break
		}
		for _, tag := range img.Tags {
			if tag == input.ID {
				matchedTags = img.Tags
				break outer
			}
		}
	}
	if len(matchedTags) == 0 {
		return &containersOutput{Body: []imageContainerRef{}}, nil
	}
	cs, err := h.runtime.ListContainers(ctx, true)
	if err != nil {
		return nil, fmt.Errorf("list containers: %w", err)
	}
	refs := make([]imageContainerRef, 0)
	for _, ct := range cs {
		if access.IsInternal(ct.Labels) || !scope.Container(ct.Labels, ct.Networks) {
			continue
		}
		if tagged(matchedTags, ct.Image) {
			refs = append(refs, imageContainerRef{ID: ct.ID, Name: ct.Name})
		}
	}
	return &containersOutput{Body: refs}, nil
}
