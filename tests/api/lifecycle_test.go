package api_test

import (
	"net/http"
	"slices"
	"testing"

	"github.com/codifystudios/tidefly/internal/plane/jobs"
	"github.com/codifystudios/tidefly/tests/testkit"
)

// The job workers carry a service from deploy through redeploy, autoscale and
// heal. Assert the containers themselves, not just that the jobs succeeded.
func TestJobLifecycle(t *testing.T) {
	p := testkit.Start(t)
	shop := project(t, p.Client, "shop")

	const text = `apiVersion: tidefly/v1
kind: service
metadata: {name: life}
spec:
  container: {image: "nginx:1.29"}
  scaling:
    autoscaling: {enabled: true, metric: cpu, target: 70, min: 1, max: 2}
`
	svc := apply(t, p, shop, text)
	spec, ok := p.Runtime.Spec("life")
	if !ok || spec.Image != "nginx:1.29" {
		t.Fatalf("deploy: containers = %v, spec = %+v", p.Runtime.Names(), spec)
	}

	// Redeploy with another image: the old container is gone, the new one runs.
	p.Client.Do(http.MethodPost, "/manifest/"+svc.ID+"/redeploy", map[string]any{"image": "nginx:1.30"}).
		Want(http.StatusOK)
	p.Eventually("the new image", func() bool {
		names := p.Runtime.Names()
		if !slices.Equal(names, []string{"life"}) {
			return false
		}
		s, _ := p.Runtime.Spec("life")
		return s.Image == "nginx:1.30" && get(p.Client, svc.ID).Status == "running"
	})

	// Autoscale adds a replica while CPU is above the target.
	p.Runtime.Use(95, 40, 10)
	p.Run(jobs.AutoscaleArgs{})
	p.Eventually("a second replica", func() bool {
		names := p.Runtime.Names()
		if len(names) != 2 {
			return false
		}
		for _, name := range names {
			s, ok := p.Runtime.Spec(name)
			if !ok || s.Image != "nginx:1.30" {
				return false
			}
		}
		return true
	})

	// HealWorker recreates a service whose containers are gone.
	for _, name := range p.Runtime.Names() {
		if err := p.Runtime.DeleteContainer(t.Context(), name, true); err != nil {
			t.Fatal(err)
		}
	}
	p.Eventually("the containers to be gone", func() bool { return len(p.Runtime.Names()) == 0 })
	p.Run(jobs.HealArgs{ServiceName: "life", Reason: "test"})
	p.Eventually("the service to recover", func() bool {
		return get(p.Client, svc.ID).Status == "running" && p.Runtime.State("life") == "running"
	})
	spec, ok = p.Runtime.Spec("life")
	if !ok || spec.Image != "nginx:1.30" {
		t.Errorf("after heal: spec = %+v, want nginx:1.30", spec)
	}
}
