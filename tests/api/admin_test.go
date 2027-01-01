package api_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/codifystudios/tidefly/tests/testkit"
)

type account struct {
	ID    string `json:"id"`
	Email string `json:"email"`
	Role  string `json:"role"`
	Name  string `json:"name"`
}

func whoami(c *testkit.Client) account {
	var out struct {
		User account `json:"user"`
	}
	c.Do(http.MethodGet, "/auth/me", nil).Want(http.StatusOK).Into(&out)
	return out.User
}

func signIn(c *testkit.Client, email, password string) int {
	return c.Anonymous().Do(http.MethodPost, "/auth/login",
		map[string]any{"email": email, "password": password}).Status
}

func TestAdministratorsManageAccounts(t *testing.T) {
	p := testkit.Start(t)
	user := map[string]any{"name": "Kim", "email": "kim@example.com", "role": "member"}
	var created struct {
		User         account `json:"user"`
		TempPassword string  `json:"temp_password"`
	}
	p.Client.Do(http.MethodPost, "/admin/users", user).Want(http.StatusOK).Into(&created)
	p.Client.Do(http.MethodPost, "/admin/users", user).Want(http.StatusConflict)
	path := "/admin/users/" + created.User.ID

	if body := p.Client.Do(http.MethodGet, "/admin/users", nil).Want(http.StatusOK).Body; !strings.Contains(string(body), "kim@example.com") {
		t.Errorf("users: %s", body)
	}
	p.Client.Do(http.MethodPatch, path, map[string]any{"role": "root"}).Want(http.StatusUnprocessableEntity)
	p.Client.Do(http.MethodPatch, path, map[string]any{"name": "Kim K."}).Want(http.StatusOK)
	var got account
	p.Client.Do(http.MethodGet, path, nil).Want(http.StatusOK).Into(&got)
	if got.Name != "Kim K." || got.Role != "member" {
		t.Errorf("user = %+v", got)
	}

	var reset struct {
		TempPassword string `json:"temp_password"`
	}
	p.Client.Do(http.MethodPost, path+"/reset-password", nil).Want(http.StatusOK).Into(&reset)
	if signIn(p.Client, "kim@example.com", created.TempPassword) == http.StatusOK {
		t.Error("the old password still works")
	}
	if status := signIn(p.Client, "kim@example.com", reset.TempPassword); status != http.StatusOK {
		t.Errorf("sign in with the new password: %d", status)
	}

	p.Client.Do(http.MethodPatch, path, map[string]any{"active": false}).Want(http.StatusOK)
	if signIn(p.Client, "kim@example.com", reset.TempPassword) == http.StatusOK {
		t.Error("a disabled account signs in")
	}
	p.Client.Do(http.MethodPut, path+"/projects", map[string]any{"project_ids": []string{created.User.ID}}).
		Want(http.StatusBadRequest)
	p.Client.Do(http.MethodDelete, path, nil).Want(http.StatusNoContent)
	p.Client.Do(http.MethodGet, path, nil).Want(http.StatusNotFound)
}

// Somebody has to be left who can manage the installation.
func TestAdministratorsKeepTheirOwnAccess(t *testing.T) {
	p := testkit.Start(t)
	path := "/admin/users/" + whoami(p.Client).ID
	p.Client.Do(http.MethodDelete, path, nil).Want(http.StatusConflict)
	p.Client.Do(http.MethodPatch, path, map[string]any{"active": false}).Want(http.StatusConflict)
	p.Client.Do(http.MethodPatch, path, map[string]any{"role": "member"}).Want(http.StatusConflict)
	p.Client.Do(http.MethodPatch, path, map[string]any{"name": "Root", "role": "admin", "active": true}).
		Want(http.StatusOK)
	p.Client.Do(http.MethodGet, "/admin/users", nil).Want(http.StatusOK)
}

func TestSettings(t *testing.T) {
	p := testkit.Start(t)
	// Events of the plane post here too, beside the test message.
	var posted atomic.Bool
	chat := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		posted.Store(len(body) > 0)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer chat.Close()

	p.Client.Do(http.MethodPatch, "/admin/settings", map[string]any{
		"instance_name": "Harbor", "smtp_password": "mail-secret",
		"external_notifications_enabled": true, "slack_webhook_url": chat.URL,
	}).Want(http.StatusOK)
	body := string(p.Client.Do(http.MethodGet, "/admin/settings", nil).Want(http.StatusOK).Body)
	if !strings.Contains(body, `"Harbor"`) || strings.Contains(body, "mail-secret") {
		t.Errorf("settings: %s", body)
	}
	p.Client.Do(http.MethodPatch, "/admin/settings", map[string]any{"traefik_base_domain": "no domain"}).
		Want(http.StatusBadRequest)

	p.Client.Do(http.MethodPost, "/admin/settings/test/slack", nil).Want(http.StatusNoContent)
	if !posted.Load() {
		t.Error("nothing arrived in the channel")
	}
	p.Client.Do(http.MethodPost, "/admin/settings/test/pigeon", nil).Want(http.StatusBadRequest)
	gone := httptest.NewServer(http.NotFoundHandler())
	defer gone.Close()
	p.Client.Do(http.MethodPatch, "/admin/settings", map[string]any{
		"discord_webhook_url": gone.URL, "smtp_host": "smtp.invalid", "smtp_from": "plane@example.com",
	}).Want(http.StatusOK)
	// A test that did not arrive says so.
	p.Client.Do(http.MethodPost, "/admin/settings/test/discord", nil).Want(http.StatusBadRequest)
	p.Client.Do(http.MethodPost, "/admin/settings/test/email", nil).Want(http.StatusBadRequest)

	p.Client.Do(http.MethodPost, "/admin/domain-check", map[string]any{"domain": "no domain"}).
		Want(http.StatusBadRequest)
	check := p.Client.Do(http.MethodPost, "/admin/domain-check", map[string]any{"domain": "nowhere.invalid"}).
		Want(http.StatusOK)
	if !strings.Contains(string(check.Body), `"ok":false`) {
		t.Errorf("domain check: %s", check.Body)
	}
}
