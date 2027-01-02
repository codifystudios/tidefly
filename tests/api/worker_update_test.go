package api_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/codifystudios/tidefly/internal/plane/platform/version"
	"github.com/codifystudios/tidefly/tests/testkit"
)

// released lets the plane under test be a release, which it offers to workers.
func released(t *testing.T, v string) {
	t.Helper()
	before := version.Version
	version.Version = v
	t.Cleanup(func() { version.Version = before })
}

func TestUpdateTheAgentOfAWorker(t *testing.T) {
	released(t, "v0.2.0")
	p := testkit.Start(t)
	w := p.Worker("edge")
	path := "/agent/workers/" + w.ID() + "/update"
	shown := func(c *testkit.Client) string {
		return string(c.Do(http.MethodGet, "/agent/workers", nil).Want(http.StatusOK).Body)
	}
	member := p.Client.Member("member@example.com")
	member.Do(http.MethodPost, path, nil).Want(http.StatusForbidden)
	p.Client.Do(http.MethodPost, "/agent/workers/nothing/update", nil).Want(http.StatusNotFound)

	asked := make(chan string, 4)
	var fail error
	restart := func(v string) {
		w.Stop()
		w.Version = v
		w.Update = func(_ context.Context, version string) error {
			asked <- version
			return fail
		}
		w.Start()
	}
	restart("v0.1.0")
	if got := shown(p.Client); !strings.Contains(got, `"update_available":true`) {
		t.Fatalf("workers: %s", got)
	}

	// The pull fails: the reason is kept for administrators.
	fail = errors.New("no space left on device")
	p.Client.Do(http.MethodPost, path, nil).Want(http.StatusNoContent)
	<-asked
	p.Eventually("the failure", func() bool { return strings.Contains(shown(p.Client), "no space left") })
	if got := shown(member); strings.Contains(got, "no space left") {
		t.Errorf("a member reads %s", got)
	}

	// The new agent does not make it, and the old one comes back.
	fail = nil
	p.Client.Do(http.MethodPost, path, nil).Want(http.StatusNoContent)
	if got := <-asked; got != "0.2.0" {
		t.Errorf("asked for %q", got)
	}
	p.Client.Do(http.MethodPost, path, nil).Want(http.StatusConflict)
	restart("v0.1.0")
	p.Eventually("the taken back update", func() bool {
		return strings.Contains(shown(p.Client), "the old agent runs again")
	})

	// It works.
	p.Client.Do(http.MethodPost, path, nil).Want(http.StatusNoContent)
	<-asked
	restart("v0.2.0")
	p.Eventually("the new agent", func() bool {
		got := shown(p.Client)
		return strings.Contains(got, `"update_available":false`) && strings.Contains(got, `"updating":false`) &&
			!strings.Contains(got, "update_error")
	})
	p.Client.Do(http.MethodPost, path, nil).Want(http.StatusConflict)

	w.Stop()
	p.Eventually("the worker to be gone", func() bool { return p.WorkerStatus(w.ID()) != "connected" })
	p.Client.Do(http.MethodPost, path, nil).Want(http.StatusConflict)
}

// A plane built from source has no version to bring agents to.
func TestNoAgentUpdateWithoutARelease(t *testing.T) {
	released(t, "dev")
	p := testkit.Start(t)
	w := p.Worker("edge")
	p.Client.Do(http.MethodPost, "/agent/workers/"+w.ID()+"/update", nil).Want(http.StatusConflict)
}
