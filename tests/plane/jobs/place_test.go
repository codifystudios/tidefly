package jobs_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/manifest"
	"github.com/codifystudios/tidefly/internal/plane/models"
)

func TestContainersStayOnTheNetworkOfTheirProject(t *testing.T) {
	for name, c := range map[string]struct {
		network        string
		exposed, proxy bool
	}{
		"exposed in a project":    {network: "tidefly_web", exposed: true, proxy: true},
		"internal in a project":   {network: "tidefly_web"},
		"exposed without project": {network: manifest.ProxyNetwork, exposed: true},
	} {
		svc := &models.Service{ID: uuid.New(), Name: "web", ProjectID: "p1"}
		resolved := &manifest.ResolvedManifest{Name: "web", Exposed: c.exposed, Labels: map[string]string{}}
		spec := built(t, svc, resolved, "web-green", c.network, false)
		if spec.Name != "web-green" || spec.Alias != "web" || spec.Network != c.network {
			t.Errorf("%s: name = %q, alias = %q, network = %q", name, spec.Name, spec.Alias, spec.Network)
		}
		if (spec.Expose != nil) != c.proxy {
			t.Errorf("%s: joins the proxy network = %v", name, spec.Expose != nil)
		}
		if spec.Labels["tidefly.project"] != "p1" || spec.Labels["tidefly.service-id"] != svc.ID.String() {
			t.Errorf("%s: labels = %v", name, spec.Labels)
		}
		if resolved.Name != "web" {
			t.Errorf("%s: the manifest was renamed to %q", name, resolved.Name)
		}
	}
}

type brokenNetworks struct{ runtime.Runtime }

func (brokenNetworks) CreateNetwork(context.Context, string) error {
	return errors.New("daemon is down")
}

func TestNoFallbackForAnUnknownNetwork(t *testing.T) {
	db := open(t)
	if name, err := manifest.Network(context.Background(), db, brokenNetworks{}, project(t, db)); err == nil {
		t.Errorf("network = %q despite a failing runtime", name)
	}
	if name, err := manifest.Network(context.Background(), db, brokenNetworks{}, uuid.NewString()); err == nil {
		t.Errorf("network = %q for a project that does not exist", name)
	}
}

func TestOthersIncludesWhatAHealLeft(t *testing.T) {
	list := []runtime.Container{
		{Name: "web", Labels: map[string]string{"tidefly.service-id": "1"}},
		{Name: "web-blue", Labels: map[string]string{"tidefly.service-id": "1"}},
		{Name: "db", Labels: map[string]string{"tidefly.service-id": "2"}},
	}
	got := manifest.Others(list, "1", "web-blue")
	if len(got) != 1 || got[0].Name != "web" {
		t.Errorf("others = %v", got)
	}
}

// built gives the spec of a container that needs no secrets.
func built(
	t *testing.T, svc *models.Service, r *manifest.ResolvedManifest, name, network string, isPodman bool,
) runtime.ContainerSpec {
	t.Helper()
	spec, err := manifest.Container(svc, r, name, network, isPodman)
	if err != nil {
		t.Fatal(err)
	}
	return spec
}
