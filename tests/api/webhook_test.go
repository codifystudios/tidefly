package api_test

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/codifystudios/tidefly/tests/testkit"
)

// push delivers a push of the branch, signed with the secret, as GitHub does.
func push(t *testing.T, p *testkit.Plane, id, secret, branch string) (int, string) {
	t.Helper()
	body := `{"ref":"refs/heads/` + branch + `","after":"abc123","pusher":{"name":"kim"}}`
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(body))
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/webhooks/"+id, strings.NewReader(body))
	req.Header.Set("X-Github-Event", "push")
	req.Header.Set("X-Hub-Signature-256", "sha256="+hex.EncodeToString(mac.Sum(nil)))
	rec := httptest.NewRecorder()
	p.Handler.ServeHTTP(rec, req)
	return rec.Code, rec.Body.String()
}

func TestWebhookRedeploys(t *testing.T) {
	p := testkit.Start(t)
	shop := project(t, p.Client, "shop")
	web := deploy(t, p, shop, "web")
	hooks := "/projects/" + shop + "/webhooks"
	var hook struct {
		ID     string `json:"id"`
		Secret string `json:"secret"`
	}
	p.Client.Do(http.MethodPost, hooks, map[string]any{
		"name": "ci", "provider": "github", "branch": "main", "trigger_type": "redeploy", "service_id": web.ID,
	}).Want(http.StatusOK).Into(&hook)
	one := hooks + "/" + hook.ID
	deliveries := func() string {
		return string(p.Client.Do(http.MethodGet, one+"/deliveries", nil).Want(http.StatusOK).Body)
	}

	if status, body := push(t, p, hook.ID, "guessed", "main"); status != http.StatusUnauthorized {
		t.Errorf("a wrong signature: %d %s", status, body)
	}
	if _, body := push(t, p, hook.ID, hook.Secret, "draft"); !strings.Contains(body, "skipped") {
		t.Errorf("another branch: %s", body)
	}
	if strings.Contains(deliveries(), "abc123") {
		t.Fatalf("a refused push was recorded: %s", deliveries())
	}
	if status, body := push(t, p, hook.ID, hook.Secret, "main"); status != http.StatusAccepted {
		t.Fatalf("push: %d %s", status, body)
	}
	p.Eventually("the delivery to succeed", func() bool {
		got := deliveries()
		if strings.Contains(got, `"failed"`) {
			t.Fatalf("delivery failed: %s", got)
		}
		return strings.Contains(got, `"success"`)
	})
	// The redeploy rolled the service: one container, under either name.
	if names := p.Runtime.Names(); len(names) != 1 || p.Runtime.State(names[0]) != "running" {
		t.Errorf("containers %v", names)
	}

	var rotated struct {
		Secret string `json:"secret"`
	}
	p.Client.Do(http.MethodPost, one+"/rotate", nil).Want(http.StatusOK).Into(&rotated)
	if status, _ := push(t, p, hook.ID, hook.Secret, "main"); status != http.StatusUnauthorized {
		t.Errorf("the old secret after rotating: %d", status)
	}
	p.Client.Do(http.MethodPatch, one, map[string]any{"active": false}).Want(http.StatusOK)
	if status, body := push(t, p, hook.ID, rotated.Secret, "main"); status != http.StatusOK ||
		strings.Contains(body, "accepted") {
		t.Errorf("a disabled webhook: %d %s", status, body)
	}
	p.Client.Do(http.MethodGet, one, nil).Want(http.StatusOK)
	p.Client.Do(http.MethodDelete, one, nil).Want(http.StatusNoContent)
	p.Client.Do(http.MethodGet, one, nil).Want(http.StatusNotFound)
}
