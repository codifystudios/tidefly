package docker

import (
	"archive/tar"
	"bytes"
	"cmp"
	"context"
	"fmt"
	"io"

	"github.com/moby/moby/client"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
)

func (d *Runtime) BuildImage(ctx context.Context, tag, dockerfile string, opts runtime.BuildOptions) error {
	buf := new(bytes.Buffer)
	tw := tar.NewWriter(buf)
	if err := tw.WriteHeader(&tar.Header{Name: "Dockerfile", Size: int64(len(dockerfile)), Mode: 0o644}); err != nil {
		return fmt.Errorf("docker build context: %w", err)
	}
	if _, err := tw.Write([]byte(dockerfile)); err != nil {
		return fmt.Errorf("docker build context: %w", err)
	}
	if err := tw.Close(); err != nil {
		return fmt.Errorf("docker build context: %w", err)
	}
	opts.Dockerfile = ""
	return d.BuildImageFromContext(ctx, tag, opts, buf)
}

func (d *Runtime) BuildImageFromContext(
	ctx context.Context, tag string, opts runtime.BuildOptions, buildCtx io.Reader,
) error {
	args := make(map[string]*string, len(opts.Args))
	for name, value := range opts.Args {
		args[name] = &value
	}
	resp, err := d.client.ImageBuild(
		ctx, buildCtx, client.ImageBuildOptions{
			Tags:        []string{tag},
			Dockerfile:  cmp.Or(opts.Dockerfile, "Dockerfile"),
			Target:      opts.Target,
			BuildArgs:   args,
			Remove:      true,
			ForceRemove: true,
		},
	)
	if err != nil {
		return fmt.Errorf("docker build %q: %w", tag, err)
	}
	defer func() { _ = resp.Body.Close() }()

	// A failed step only shows in the output.
	if err := streamError(resp.Body); err != nil {
		return fmt.Errorf("docker build %q: %w", tag, err)
	}
	return nil
}
