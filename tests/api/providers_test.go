package api_test

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/codifystudios/tidefly/tests/testkit"
)

// provider plays one kind of forge: the answers by path, and the header that
// signs the token "right" in.
type provider struct {
	host          string
	header, value string
	answers       map[string]string
	repos         string
	branches      []string
}

var providers = map[string]provider{
	"github": {
		host: "api.github.com", header: "Authorization", value: "Bearer right",
		answers: map[string]string{
			"/user": `{}`,
			"/user/repos": `[{"id":7,"name":"shop","full_name":"kim/shop","private":true,
				"clone_url":"https://github.com/kim/shop.git","default_branch":"main"}]`,
			"/repos/kim/shop/branches": `[{"name":"main","commit":{"sha":"abc123"}}]`,
		},
		repos: "/user/repos", branches: []string{"kim", "shop"},
	},
	"gitlab": {
		header: "PRIVATE-TOKEN", value: "right",
		answers: map[string]string{
			"/api/v4/user": `{}`,
			"/api/v4/projects": `[{"id":7,"name":"The Shop","path_with_namespace":"kim/shop","visibility":"private",
				"http_url_to_repo":"https://gitlab.com/kim/shop.git","default_branch":"main"}]`,
			"/api/v4/projects/team%2Fweb%2Fshop/repository/branches": `[{"name":"main","commit":{"id":"abc123"}}]`,
		},
		// A group inside a group is part of the owner.
		repos: "/api/v4/projects", branches: []string{"team%2Fweb", "shop"},
	},
	"gitea": {
		header: "Authorization", value: "token right",
		answers: map[string]string{
			"/api/v1/user": `{}`,
			"/api/v1/repos/search": `{"data":[{"id":7,"name":"shop","full_name":"kim/shop","private":true,
				"clone_url":"https://git.example/kim/shop.git","default_branch":"main"}]}`,
			"/api/v1/repos/kim/shop/branches": `[{"name":"main","commit":{"id":"abc123"}}]`,
		},
		repos: "/api/v1/repos/search", branches: []string{"kim", "shop"},
	},
	"bitbucket": {
		host: "api.bitbucket.org", header: "Authorization", value: "Basic " + base64.StdEncoding.EncodeToString([]byte("kim:right")),
		answers: map[string]string{
			"/2.0/user": `{}`,
			"/2.0/repositories/kim": `{"values":[{"uuid":"{7}","name":"The Shop","full_name":"kim/shop",
				"is_private":true,"mainbranch":{"name":"main"},
				"links":{"clone":[{"name":"ssh","href":"git@bitbucket.org:kim/shop.git"},
				{"name":"https","href":"https://bitbucket.org/kim/shop.git"}]}}]}`,
			"/2.0/repositories/kim/shop/refs/branches": `{"values":[{"name":"main","target":{"hash":"abc123"}}]}`,
		},
		repos: "/2.0/repositories/kim", branches: []string{"kim", "shop"},
	},
}

// serve answers for the provider, with status and broken bodies on demand, and
// returns the address to enter for it.
func (pr provider) serve(t *testing.T, mode *string) string {
	t.Helper()
	answer := func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Header.Get(pr.header) != pr.value:
			w.WriteHeader(http.StatusUnauthorized)
		case *mode == "down":
			w.WriteHeader(http.StatusBadGateway)
		case *mode == "garbage":
			_, _ = w.Write([]byte("<html>"))
		default:
			body, ok := pr.answers[r.URL.EscapedPath()]
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			_, _ = w.Write([]byte(body))
		}
	}
	if pr.host != "" {
		testkit.Play(t, pr.host, answer)
		return ""
	}
	server := httptest.NewServer(http.HandlerFunc(answer))
	t.Cleanup(server.Close)
	return server.URL
}

func TestEveryGitProvider(t *testing.T) {
	for kind, pr := range providers {
		t.Run(kind, func(t *testing.T) {
			p := testkit.Start(t)
			mode := ""
			url := pr.serve(t, &mode)
			add := func(token string) string {
				var out struct {
					ID string `json:"id"`
				}
				body := map[string]any{"name": kind, "provider": kind, "token": token}
				if url != "" {
					body["base_url"] = url
				}
				if kind == "bitbucket" {
					body["username"] = "kim"
				}
				p.Client.Do(http.MethodPost, "/git/integrations", body).Want(http.StatusOK).Into(&out)
				return "/git/integrations/" + out.ID
			}
			ask := func(method, path string) string {
				return string(p.Client.Do(method, path, nil).Want(http.StatusOK).Body)
			}
			good, stale := add("right"), add("stale")
			if got := ask(http.MethodPost, good+"/validate"); !strings.Contains(got, `"valid":true`) {
				t.Errorf("validate: %s", got)
			}
			if got := ask(http.MethodPost, stale+"/validate"); !strings.Contains(got, "invalid") {
				t.Errorf("validate a stale token: %s", got)
			}
			repos := ask(http.MethodGet, good+"/repositories")
			for _, want := range []string{`"full_name":"kim/shop"`, `"private":true`, "/kim/shop.git", `"default_branch":"main"`} {
				if !strings.Contains(repos, want) {
					t.Errorf("repositories lack %s: %s", want, repos)
				}
			}
			branches := good + "/repositories/" + strings.Join(pr.branches, "/") + "/branches"
			if got := ask(http.MethodGet, branches); !strings.Contains(got, "abc123") {
				t.Errorf("branches: %s", got)
			}
			for _, mode = range []string{"down", "garbage"} {
				for _, path := range []string{good + "/repositories", branches} {
					p.Client.Do(http.MethodGet, path, nil).Want(http.StatusInternalServerError)
				}
			}
			mode = "down"
			if got := ask(http.MethodPost, good+"/validate"); !strings.Contains(got, `"valid":false`) {
				t.Errorf("validate while it is down: %s", got)
			}
		})
	}
}

// Times are written as UTC, wherever the plane runs.
func TestGitTimesAreUTC(t *testing.T) {
	p := testkit.Start(t)
	var out struct {
		ID        string    `json:"id"`
		CreatedAt time.Time `json:"created_at"`
	}
	p.Client.Do(http.MethodPost, "/git/integrations",
		map[string]any{"name": "code", "provider": "github", "token": "x"}).Want(http.StatusOK).Into(&out)
	p.Client.Do(http.MethodGet, "/git/integrations/"+out.ID, nil).Want(http.StatusOK).Into(&out)
	if age := time.Since(out.CreatedAt); age < -time.Minute || age > time.Minute {
		t.Errorf("created %v ago: %v", age, out.CreatedAt)
	}
}
