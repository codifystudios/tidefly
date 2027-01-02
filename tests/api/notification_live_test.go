package api_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/codifystudios/tidefly/internal/plane/models"
	"github.com/codifystudios/tidefly/tests/testkit"
)

// The dashboard puts a live notification straight into its list, so the event
// has to carry the same fields as the list.
func TestLiveNotificationIsComplete(t *testing.T) {
	p := testkit.Start(t)
	shop := project(t, p.Client, "shop")
	url := "ws" + strings.TrimPrefix(p.URL(), "http") + "/api/v1/ws?token=" + p.Client.Token()
	conn, _, err := websocket.DefaultDialer.DialContext(t.Context(), url, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	p.Runtime.SetFailure("CreateContainer", errors.New("no space left"))
	p.Client.Do(http.MethodPost, "/manifest", map[string]any{"name": "web", "image": "nginx:1.29", "project_id": shop}).
		Want(http.StatusOK)

	if err := conn.SetReadDeadline(time.Now().Add(20 * time.Second)); err != nil {
		t.Fatal(err)
	}
	for {
		var event struct {
			Type    string          `json:"type"`
			Payload json.RawMessage `json:"payload"`
		}
		if err := conn.ReadJSON(&event); err != nil {
			t.Fatalf("no notification: %v", err)
		}
		if event.Type != "notification.created" {
			continue
		}
		var n models.Notification
		if err := json.Unmarshal(event.Payload, &n); err != nil {
			t.Fatal(err)
		}
		if n.ID == "" || n.ContainerName == "" || n.Severity == "" || n.UpdatedAt.IsZero() || n.OccurrenceCount == 0 {
			t.Errorf("payload = %s", event.Payload)
		}
		return
	}
}
