package podman

import (
	"archive/tar"
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/codifystudios/podkit/api/types/container"
	"github.com/codifystudios/podkit/api/types/image"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
)

// PullImage fetches the image unless it is there already.
func (p *Runtime) PullImage(ctx context.Context, ref string) error {
	img := qualifyImage(ref)
	if ok, err := p.c.ImageExists(ctx, img); err == nil && ok {
		return nil
	}
	return p.RefreshImage(ctx, img)
}

// RefreshImage asks the registry even if the image is there.
func (p *Runtime) RefreshImage(ctx context.Context, ref string) error {
	img := qualifyImage(ref)
	stream, err := p.c.ImagePull(ctx, img, image.PullOptions{})
	if err != nil {
		return fmt.Errorf("podman pull image %q: %w", img, err)
	}
	defer func() { _ = stream.Close() }()
	for {
		if _, err := stream.Next(); errors.Is(err, io.EOF) {
			return nil
		} else if err != nil {
			return fmt.Errorf("podman pull image %q: %w", img, err)
		}
	}
}

func (p *Runtime) ListImages(ctx context.Context) ([]runtime.Image, error) {
	list, err := p.c.ImageList(ctx, image.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("podman list images: %w", err)
	}
	internal := p.internalImageIDs(ctx)
	result := make([]runtime.Image, 0, len(list))
	for _, img := range list {
		id := shortID(img.ID)
		if !hasRealTag(img.RepoTags) || internal[id] {
			continue
		}
		result = append(result, runtime.Image{ID: id, Tags: img.RepoTags, Size: img.Size, Created: img.Created.Time})
	}
	return result, nil
}

// internalImageIDs names the images only internal containers use. On failure
// they show up in the list, which does no harm.
func (p *Runtime) internalImageIDs(ctx context.Context) map[string]bool {
	list, err := p.c.ContainerList(ctx, container.ListOptions{All: true})
	if err != nil {
		return nil
	}
	internal := map[string]bool{}
	for _, c := range list {
		id := shortID(c.ImageID)
		is := c.Labels[runtime.LabelInternal] == runtime.LabelTrue
		if before, seen := internal[id]; seen {
			is = is && before
		}
		internal[id] = is
	}
	return internal
}

func hasRealTag(tags []string) bool {
	for _, t := range tags {
		if t != "" && !strings.Contains(t, "<none>") {
			return true
		}
	}
	return false
}

func (p *Runtime) DeleteImage(ctx context.Context, id string, force bool) error {
	if _, err := p.c.ImageRemove(ctx, id, image.RemoveOptions{Force: force}); err != nil {
		return fmt.Errorf("podman delete image %q: %w", id, err)
	}
	return nil
}

func (p *Runtime) ImageID(ctx context.Context, ref string) (string, error) {
	img := qualifyImage(ref)
	ok, err := p.c.ImageExists(ctx, img)
	if err != nil {
		return "", fmt.Errorf("podman find image %q: %w", img, err)
	}
	if !ok {
		return "", nil
	}
	in, err := p.c.ImageInspect(ctx, img)
	if err != nil {
		return "", fmt.Errorf("podman inspect image %q: %w", img, err)
	}
	return in.ID, nil
}

func (p *Runtime) InspectImage(ctx context.Context, tag string) (*runtime.ImageInspect, error) {
	in, err := p.c.ImageInspect(ctx, tag)
	if err != nil {
		return nil, fmt.Errorf("podman inspect image %q: %w", tag, err)
	}
	result := &runtime.ImageInspect{}
	if in.Config != nil {
		result.Cmd, result.Entrypoint = in.Config.Cmd, in.Config.Entrypoint
	}
	return result, nil
}

func (p *Runtime) BuildImage(ctx context.Context, tag, dockerfile string, opts runtime.BuildOptions) error {
	dockerfile = qualifyDockerfile(dockerfile)
	buf := new(bytes.Buffer)
	tw := tar.NewWriter(buf)
	if err := tw.WriteHeader(&tar.Header{Name: "Dockerfile", Size: int64(len(dockerfile)), Mode: 0o644}); err != nil {
		return fmt.Errorf("podman build context: %w", err)
	}
	if _, err := tw.Write([]byte(dockerfile)); err != nil {
		return fmt.Errorf("podman build context: %w", err)
	}
	if err := tw.Close(); err != nil {
		return fmt.Errorf("podman build context: %w", err)
	}
	opts.Dockerfile = ""
	return p.BuildImageFromContext(ctx, tag, opts, buf)
}

func (p *Runtime) BuildImageFromContext(
	ctx context.Context, tag string, opts runtime.BuildOptions, buildCtx io.Reader,
) error {
	dockerfilePath := cmp.Or(opts.Dockerfile, "Dockerfile")
	qualified := QualifyContext(buildCtx, dockerfilePath)
	defer func() { _ = qualified.Close() }()
	stream, err := p.c.ImageBuild(ctx, qualified, image.BuildOptions{
		Containerfile: dockerfilePath,
		Target:        opts.Target,
		BuildArgs:     opts.Args,
		Tags:          []string{tag},
		Remove:        new(true),
		ForceRemove:   true,
	})
	if err != nil {
		return fmt.Errorf("podman build %q: %w", tag, err)
	}
	defer func() { _ = stream.Close() }()
	for {
		if _, err := stream.Next(); errors.Is(err, io.EOF) {
			return nil
		} else if err != nil {
			return fmt.Errorf("podman build %q: %w", tag, err)
		}
	}
}

// qualifyDockerfile writes out the registry of short names in FROM lines.
func qualifyDockerfile(dockerfile string) string {
	lines := strings.Split(dockerfile, "\n")
	stages := map[string]bool{}
	for i, line := range lines {
		parts := strings.Fields(line)
		if len(parts) < 2 || !strings.EqualFold(parts[0], "FROM") {
			continue
		}
		at := 1
		for at < len(parts)-1 && strings.HasPrefix(parts[at], "--") {
			at++
		}
		img := parts[at]
		// An earlier stage is not an image to pull.
		if img != "scratch" && !strings.Contains(img, "$") && !stages[strings.ToLower(img)] {
			parts[at] = qualifyImage(img)
			lines[i] = strings.Join(parts, " ")
		}
		if len(parts) > at+2 && strings.EqualFold(parts[at+1], "AS") {
			stages[strings.ToLower(parts[at+2])] = true
		}
	}
	return strings.Join(lines, "\n")
}

func (p *Runtime) PruneImages(ctx context.Context, before time.Time) (int, error) {
	reports, err := p.c.ImagePrune(ctx, image.PruneOptions{
		Confirm: true,
		Filters: map[string][]string{"until": {strconv.FormatInt(before.Unix(), 10)}},
	})
	removed := 0
	for _, r := range reports {
		if r.Error == "" {
			removed++
		}
	}
	if err != nil {
		return removed, fmt.Errorf("podman prune images: %w", err)
	}
	return removed, nil
}
