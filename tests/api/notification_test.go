package api_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/codifystudios/tidefly/internal/plane/models"
	"github.com/codifystudios/tidefly/tests/testkit"
)

func TestNotifications(t *testing.T) {
	p := testkit.Start(t)
	for _, id := range []string{"01AAAAAAAAAAAAAAAAAAAAAAAA", "01BBBBBBBBBBBBBBBBBBBBBBBB"} {
		if err := p.DB.Create(&models.Notification{
			ID: id, ContainerID: "web", ContainerName: "web-" + id[:3], Severity: "ERROR",
			Message: "it broke " + id[:3], Fingerprint: id,
		}).Error; err != nil {
			t.Fatal(err)
		}
	}
	count := func() string {
		return strings.TrimSpace(string(p.Client.Do(http.MethodGet, "/notifications/count", nil).Want(http.StatusOK).Body))
	}
	if !strings.Contains(count(), `"count":2`) {
		t.Errorf("unread: %s", count())
	}
	p.Client.Do(http.MethodPost, "/notifications/01AAAAAAAAAAAAAAAAAAAAAAAA/acknowledge", nil).Want(http.StatusNoContent)
	if !strings.Contains(count(), `"count":1`) {
		t.Errorf("unread after reading one: %s", count())
	}
	unread := string(p.Client.Do(http.MethodGet, "/notifications", nil).Want(http.StatusOK).Body)
	all := string(p.Client.Do(http.MethodGet, "/notifications/all", nil).Want(http.StatusOK).Body)
	if strings.Contains(unread, "it broke 01A") || !strings.Contains(all, "it broke 01A") {
		t.Errorf("unread: %s\nall: %s", unread, all)
	}
	p.Client.Do(http.MethodDelete, "/notifications/acknowledged", nil).Want(http.StatusNoContent)
	p.Client.Do(http.MethodDelete, "/notifications/01BBBBBBBBBBBBBBBBBBBBBBBB", nil).Want(http.StatusNoContent)
	left := string(p.Client.Do(http.MethodGet, "/notifications/all", nil).Want(http.StatusOK).Body)
	if strings.Contains(left, "it broke") {
		t.Errorf("left: %s", left)
	}
}
