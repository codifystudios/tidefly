package docker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	cerrdefs "github.com/containerd/errdefs"
	"github.com/moby/moby/api/types/jsonstream"
	"github.com/moby/moby/client"
)

func (d *Runtime) ListImages(ctx context.Context) ([]runtime.Image, error) {
	list, err := d.client.ImageList(ctx, client.ImageListOptions{})
	if err != nil {
		return nil, fmt.Errorf("docker list images: %w", err)
	}
	internalImages := map[string]bool{}
	if all, err := d.client.ContainerList(ctx, client.ContainerListOptions{All: true}); err == nil {
		for _, ct := range all.Items {
			if ct.Labels[runtime.LabelInternal] == runtime.LabelTrue {
				internalImages[normalizeImageRef(ct.Image)] = true
			}
		}
	}
	result := make([]runtime.Image, 0, len(list.Items))
	for _, img := range list.Items {
		if !hasRealTag(img.RepoTags) || isInternalImage(img.RepoTags, internalImages) {
			continue
		}
		id := img.ID
		if len(id) > 19 {
			id = id[7:19]
		}
		result = append(
			result, runtime.Image{
				ID:      id,
				Tags:    img.RepoTags,
				Size:    img.Size,
				Created: time.Unix(img.Created, 0),
			},
		)
	}
	return result, nil
}

func (d *Runtime) DeleteImage(ctx context.Context, id string, force bool) error {
	_, err := d.client.ImageRemove(ctx, id, client.ImageRemoveOptions{Force: force})
	return err
}

func hasRealTag(tags []string) bool {
	for _, t := range tags {
		if t != "" && t != "<none>" && t != "<none>:<none>" {
			return true
		}
	}
	return false
}

func normalizeImageRef(ref string) string {
	ref = strings.TrimPrefix(ref, "docker.io/library/")
	ref = strings.TrimPrefix(ref, "docker.io/")
	return ref
}

func isInternalImage(tags []string, internal map[string]bool) bool {
	for _, t := range tags {
		if internal[t] || internal[normalizeImageRef(t)] {
			return true
		}
	}
	return false
}

func (d *Runtime) ImageID(ctx context.Context, ref string) (string, error) {
	inspect, err := d.client.ImageInspect(ctx, ref)
	if cerrdefs.IsNotFound(err) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("docker inspect image %q: %w", ref, err)
	}
	return inspect.ID, nil
}

func (d *Runtime) InspectImage(ctx context.Context, tag string) (*runtime.ImageInspect, error) {
	inspect, err := d.client.ImageInspect(ctx, tag)
	if err != nil {
		return nil, fmt.Errorf("docker inspect image %q: %w", tag, err)
	}
	result := &runtime.ImageInspect{}
	if c := inspect.Config; c != nil {
		result.Cmd, result.Entrypoint = c.Cmd, c.Entrypoint
	}
	return result, nil
}

// streamError returns the failure a pull or build reports in its output. Newer
// daemons only word it in errorDetail.
func streamError(r io.Reader) error {
	dec := json.NewDecoder(r)
	for {
		var line struct {
			jsonstream.Message
			Text string `json:"error"`
		}
		if err := dec.Decode(&line); errors.Is(err, io.EOF) {
			return nil
		} else if err != nil {
			return err
		}
		if line.Error != nil && line.Error.Message != "" {
			return errors.New(line.Error.Message)
		}
		if line.Text != "" {
			return errors.New(line.Text)
		}
	}
}

func (d *Runtime) PruneImages(ctx context.Context, before time.Time) (int, error) {
	untagged := client.Filters{}.Add("dangling", "true")
	// The report also names layers, so the images are counted around the call.
	had, err := d.client.ImageList(ctx, client.ImageListOptions{Filters: untagged})
	if err != nil {
		return 0, fmt.Errorf("docker list untagged images: %w", err)
	}
	filters := untagged.Clone().Add("until", strconv.FormatInt(before.Unix(), 10))
	if _, err := d.client.ImagePrune(ctx, client.ImagePruneOptions{Filters: filters}); err != nil {
		return 0, fmt.Errorf("docker prune images: %w", err)
	}
	left, err := d.client.ImageList(ctx, client.ImageListOptions{Filters: untagged})
	if err != nil {
		return 0, fmt.Errorf("docker list untagged images: %w", err)
	}
	return max(len(had.Items)-len(left.Items), 0), nil
}
