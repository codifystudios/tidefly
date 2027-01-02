package rollout_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"gorm.io/gorm"

	"github.com/codifystudios/tidefly/internal/plane/manifest"
	"github.com/codifystudios/tidefly/internal/plane/models"
	"github.com/codifystudios/tidefly/internal/plane/rollout"
)

// update runs an update and reports how often started ran.
func update(
	db *gorm.DB, rt *server, svc *models.Service, scaling manifest.ResolvedScaling, volumes ...manifest.VolumeSpec,
) (int, error) {
	resolved := &manifest.ResolvedManifest{Scaling: scaling}
	resolved.Container.Image, resolved.Container.Volumes = "nginx", volumes
	started := 0
	err := rollout.Update(context.Background(), db, rt, nil, svc, resolved, func() error { started++; return nil })
	return started, err
}

func TestRollingKeepsAllReplicasServing(t *testing.T) {
	db := open(t)
	for _, suffixes := range [][]string{{""}, {"", "-2", "-3"}} {
		svc, rt := serving(t, db, suffixes...)
		old := rt.names()

		started, err := update(db, rt, svc, manifest.ResolvedScaling{Strategy: "rolling", Replicas: len(suffixes)})
		if err != nil {
			t.Fatal(err)
		}
		got := rt.names()
		if len(got) != len(old) || slices.Equal(got, old) {
			t.Errorf("containers %v, before %v", got, old)
		}
		if rt.fewest != len(old) || len(rt.named) != len(old) || started != 1 {
			t.Errorf("fewest %d, %d named, started %d times", rt.fewest, len(rt.named), started)
		}
	}
}

func TestRollingKeepsTheOldOnSickImage(t *testing.T) {
	db := open(t)
	svc, rt := serving(t, db, "", "-2", "-3")
	rt.sick = svc.Name + "-4"

	started, err := update(db, rt, svc, manifest.ResolvedScaling{Replicas: 3})
	if !errors.Is(err, manifest.ErrUnhealthy) {
		t.Fatalf("err = %v", err)
	}
	if got := rt.names(); !slices.Equal(got, want(svc, "", "-2", "-3")) || started != 0 {
		t.Errorf("containers %v, started %d times", got, started)
	}
}

func TestUpdateRecreates(t *testing.T) {
	db := open(t)
	tests := map[string]struct {
		strategy string
		volumes  []manifest.VolumeSpec
	}{
		"asked for": {strategy: "recreate"},
		"volume":    {strategy: "rolling", volumes: []manifest.VolumeSpec{{Name: "data", MountPath: "/data"}}},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			svc, rt := serving(t, db, "")
			scaling := manifest.ResolvedScaling{Strategy: tt.strategy, Replicas: 1}
			if _, err := update(db, rt, svc, scaling, tt.volumes...); err != nil {
				t.Fatal(err)
			}
			// The old container is gone before the new one starts.
			if got := rt.names(); rt.fewest != 0 || !slices.Equal(got, want(svc, "")) {
				t.Errorf("fewest %d, containers %v", rt.fewest, got)
			}
		})
	}
}
