package api_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/codifystudios/tidefly/tests/testkit"
)

// forge is a Gitea with one repository, open to the token "right".
func forge(t *testing.T) string {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "token right" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/api/v1/user":
		case "/api/v1/repos/search":
			_, _ = w.Write([]byte(`{"data":[{"id":1,"name":"shop","full_name":"kim/shop","default_branch":"main"}]}`))
		case "/api/v1/repos/kim/shop/branches":
			_, _ = w.Write([]byte(`[{"name":"main","commit":{"id":"abc"}}]`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(server.Close)
	return server.URL
}

func TestGitIntegrations(t *testing.T) {
	p := testkit.Start(t)
	url := forge(t)
	owner, other := p.Client.Member("owner@example.com"), p.Client.Member("other@example.com")
	add := func(token string) string {
		var out struct {
			ID string `json:"id"`
		}
		created := owner.Do(http.MethodPost, "/git/integrations",
			map[string]any{"name": "forge", "provider": "gitea", "base_url": url, "token": token}).Want(http.StatusOK)
		if strings.Contains(string(created.Body), `"`+token+`"`) {
			t.Errorf("the token comes back: %s", created.Body)
		}
		created.Into(&out)
		return out.ID
	}
	owner.Do(http.MethodPost, "/git/integrations",
		map[string]any{"name": "x", "provider": "gitea", "token": "right"}).Want(http.StatusBadRequest)
	good, bad := "/git/integrations/"+add("right"), "/git/integrations/"+add("stale")

	for path, want := range map[string]string{good: `"valid":true`, bad: `"valid":false`} {
		got := owner.Do(http.MethodPost, path+"/validate", nil).Want(http.StatusOK)
		if !strings.Contains(string(got.Body), want) {
			t.Errorf("validate: %s, want %s", got.Body, want)
		}
	}
	repos := owner.Do(http.MethodGet, good+"/repositories", nil).Want(http.StatusOK)
	branches := owner.Do(http.MethodGet, good+"/repositories/kim/shop/branches", nil).Want(http.StatusOK)
	if !strings.Contains(string(repos.Body), "kim/shop") || !strings.Contains(string(branches.Body), `"main"`) {
		t.Errorf("repositories %s, branches %s", repos.Body, branches.Body)
	}

	// Sharing with a project lets its members use it, and only its owner change it.
	shop := project(t, p.Client, "shop")
	other.Do(http.MethodGet, good, nil).Want(http.StatusNotFound)
	p.Client.Do(http.MethodPut, "/admin/users/"+whoami(other).ID+"/projects",
		map[string]any{"project_ids": []string{shop}}).Want(http.StatusOK)
	owner.Do(http.MethodPut, good+"/shares", map[string]any{"project_ids": []string{shop}}).Want(http.StatusOK)
	other.Do(http.MethodGet, good, nil).Want(http.StatusOK)
	other.Do(http.MethodGet, good+"/repositories", nil).Want(http.StatusOK)
	other.Do(http.MethodDelete, good, nil).Want(http.StatusForbidden)
	owner.Do(http.MethodDelete, good, nil).Want(http.StatusNoContent)
	other.Do(http.MethodGet, good, nil).Want(http.StatusNotFound)
}
