package container

import (
	"context"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/nodes"
)

// target is a container the user may reach, and the runtime of its server.
type target struct {
	*runtime.ContainerDetails
	rt runtime.Runtime
}

// authorize returns the container if the signed-in user may reach it. Others
// are told it does not exist.
func (h *Handler) authorize(ctx context.Context, workerID, id string) (target, error) {
	scope, err := h.access.Scope(ctx)
	if err != nil {
		return target{}, err
	}
	scope = scope.On(workerID)
	rt, err := h.nodes.Runtime(ctx, workerID)
	switch {
	// Only who has something on the server learns that it is offline.
	case errors.Is(err, nodes.ErrOffline) && (scope.Admin || scope.Any()):
		return target{}, huma503("the server of this container is offline")
	case errors.Is(err, nodes.ErrOffline), errors.Is(err, nodes.ErrGone):
		return target{}, huma404("container not found")
	case err != nil:
		return target{}, err
	}
	details, err := rt.GetContainer(ctx, id)
	if err != nil || !scope.Container(details.Labels, details.Networks) {
		return target{}, huma404("container not found")
	}
	details.WorkerID, details.WorkerName = workerID, h.nodes.Name(ctx, workerID)
	return target{ContainerDetails: details, rt: rt}, nil
}

type targetKey struct{}

// authorized guards the streaming routes of one container.
func (h *Handler) authorized(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		t, err := h.authorize(r.Context(), r.URL.Query().Get("worker"), chi.URLParam(r, "id"))
		if err != nil {
			http.Error(w, `{"error":"container not found"}`, http.StatusNotFound)
			return
		}
		next(w, r.WithContext(context.WithValue(r.Context(), targetKey{}, t)))
	}
}

// targetOf is the container a streaming route was authorized for.
func targetOf(r *http.Request) target {
	t, _ := r.Context().Value(targetKey{}).(target)
	return t
}

func (h *Handler) visible(ctx context.Context, list []runtime.Container) ([]runtime.Container, error) {
	scope, err := h.access.Scope(ctx)
	if err != nil {
		return nil, err
	}
	result := make([]runtime.Container, 0, len(list))
	for _, c := range list {
		if c.Labels["tidefly.internal"] != "true" && scope.On(c.WorkerID).Container(c.Labels, c.Networks) {
			result = append(result, c)
		}
	}
	return result, nil
}
