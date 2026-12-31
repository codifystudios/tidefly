package reconciler_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/codifystudios/tidefly/internal/plane/manifest"
	"github.com/codifystudios/tidefly/internal/plane/models"
	"github.com/codifystudios/tidefly/internal/plane/nodes"
	applogger "github.com/codifystudios/tidefly/internal/plane/platform/logger"
	"github.com/codifystudios/tidefly/internal/plane/reconciler"
	"github.com/codifystudios/tidefly/internal/plane/rollout"
	"github.com/codifystudios/tidefly/internal/plane/secret"
)

const withSecret = `{"apiVersion":"tidefly/v1","kind":"service","metadata":{"name":"web"},
"spec":{"container":{"image":"nginx","env":[{"name":"PASSWORD","secret":"db"}]}}}`

func TestAHealKeepsTheValueTheServiceRunsWith(t *testing.T) {
	db := open(t)
	store := secret.NewStore(db, make([]byte, 32))
	project := models.Project{ID: uuid.NewString()}
	project.Name, project.NetworkName = project.ID, project.ID
	if err := db.Create(&project).Error; err != nil {
		t.Fatal(err)
	}
	set := func(value string) {
		if _, err := store.Set(t.Context(), project.ID, "db", value); err != nil {
			t.Fatal(err)
		}
	}
	set("first")

	svc, rt := crashed(t, db)
	svc.ProjectID, svc.ManifestJSON = project.ID, withSecret
	if err := db.Save(svc).Error; err != nil {
		t.Fatal(err)
	}
	var envs [][]string
	rt.env = func(env []string) { envs = append(envs, env) }
	log, err := applogger.New(false, db)
	if err != nil {
		t.Fatal(err)
	}
	r := reconciler.New(db, nodes.New(db, rt, nil), nil, nil, log, rollout.NewLocks(), store)

	heal := func() {
		t.Helper()
		rt.containers = nil
		if err := r.Heal(context.Background(), svc.ID); err != nil {
			t.Fatal(err)
		}
	}
	// A service that never started with the secret gets the newest value and keeps it.
	heal()
	set("second")
	heal()
	want := []string{"PASSWORD=first"}
	if len(envs) != 2 || !slices.Equal(envs[0], want) || !slices.Equal(envs[1], want) {
		t.Fatalf("containers got %v", envs)
	}

	var stored models.Service
	if err := db.First(&stored, "id = ?", svc.ID).Error; err != nil {
		t.Fatal(err)
	}
	if stored.SecretVersions["db"] != 1 || stored.ManifestJSON != withSecret {
		t.Errorf("pins %v, manifest %s", stored.SecretVersions, stored.ManifestJSON)
	}
	list, err := store.List(t.Context(), project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].Version != 2 || len(list[0].Services) != 1 || !list[0].Services[0].Outdated {
		t.Errorf("list: %+v", list)
	}

	// A deploy takes the newest value.
	resolved := resolvedOf(t)
	versions, err := store.Fill(t.Context(), &stored, resolved, false)
	if err != nil || versions["db"] != 2 || resolved.Container.Secrets["db"] != "second" {
		t.Errorf("deploy: %v, %v", versions, err)
	}

	if err := store.Delete(t.Context(), project.ID, "db"); !errors.Is(err, secret.ErrInUse) {
		t.Errorf("delete of a used secret: %v", err)
	}
	other := stored
	other.ProjectID = uuid.NewString()
	if _, err := store.Fill(t.Context(), &other, resolvedOf(t), false); !errors.Is(err, secret.ErrMissing) {
		t.Errorf("secret of another project: %v", err)
	}
	// Without a value there is no container with an empty variable.
	if _, err := manifest.Container(&stored, resolvedOf(t), "web", "n", false); err == nil {
		t.Error("a container was described without the value")
	}

	db.Delete(&stored)
	if err := store.Delete(t.Context(), project.ID, "db"); err != nil {
		t.Errorf("delete of an unused secret: %v", err)
	}
}

func resolvedOf(t *testing.T) *manifest.ResolvedManifest {
	t.Helper()
	normalized, err := manifest.Normalize([]byte(withSecret))
	if err != nil {
		t.Fatal(err)
	}
	resolved, err := resolveJSON(normalized)
	if err != nil {
		t.Fatal(err)
	}
	return resolved
}

func resolveJSON(text string) (*manifest.ResolvedManifest, error) {
	var m manifest.ServiceManifest
	if err := json.Unmarshal([]byte(text), &m); err != nil {
		return nil, err
	}
	return manifest.Resolve(&m)
}
