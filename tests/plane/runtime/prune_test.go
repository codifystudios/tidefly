package runtime_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
)

// A prune covers every image of the server, so this only runs where the server
// is for the test alone.
func TestPrune(t *testing.T) {
	if os.Getenv("TEST_PRUNE") == "" {
		t.Skip("TEST_PRUNE is not set")
	}
	rt := open(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	const tag, holder, net = "localhost/vt-prune:latest", "vt-prune", "vt-prune"
	t.Cleanup(func() {
		_ = rt.DeleteContainer(context.WithoutCancel(ctx), holder, true)
		_ = rt.DeleteNetwork(context.WithoutCancel(ctx), net)
		_ = rt.DeleteImage(context.WithoutCancel(ctx), tag, true)
	})
	if err := rt.CreateNetwork(ctx, net); err != nil {
		t.Fatal(err)
	}

	// Three builds under one tag leave two images without it.
	var ids []string
	for _, version := range []string{"1", "2", "3"} {
		file := "FROM docker.io/library/alpine:3\nCMD [\"sleep\", \"60" + version + "\"]\n"
		if err := rt.BuildImage(ctx, tag, file, runtime.BuildOptions{}); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, imageID(ctx, t, rt, tag))
		if version == "1" {
			if err := rt.CreateContainer(ctx, runtime.ContainerSpec{Name: holder, Image: tag, Network: net}); err != nil {
				t.Fatal(err)
			}
		}
	}

	if _, err := rt.PruneImages(ctx, time.Now().Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := rt.InspectImage(ctx, ids[1]); err != nil {
		t.Errorf("a new image is gone: %v", err)
	}
	removed, err := rt.PruneImages(ctx, time.Now().Add(time.Minute))
	if err != nil || removed < 1 {
		t.Errorf("removed %d, %v", removed, err)
	}
	for i, kept := range []bool{true, false, true} {
		if _, err := rt.InspectImage(ctx, ids[i]); (err == nil) != kept {
			t.Errorf("build %d: kept = %v, %v", i+1, err == nil, err)
		}
	}
}

func imageID(ctx context.Context, t *testing.T, rt runtime.Runtime, tag string) string {
	t.Helper()
	list, err := rt.ListImages(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, img := range list {
		for _, have := range img.Tags {
			if have == tag {
				return img.ID
			}
		}
	}
	t.Fatalf("no image %s", tag)
	return ""
}
