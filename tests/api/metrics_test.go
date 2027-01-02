package api_test

import (
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/codifystudios/tidefly/internal/plane/jobs"
	"github.com/codifystudios/tidefly/tests/testkit"
)

// A chart must not wait for the next measurement: a new connection gets the
// ones taken before.
func TestConnectingBringsEarlierMeasurements(t *testing.T) {
	p := testkit.Start(t)
	p.Run(jobs.MetricsArgs{})
	p.Run(jobs.MetricsArgs{})

	url := "ws" + strings.TrimPrefix(p.URL(), "http") + "/api/v1/ws?token=" + p.Client.Token()
	conn, _, err := websocket.DefaultDialer.DialContext(t.Context(), url, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	if err := conn.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	seen := map[time.Time]bool{}
	for len(seen) < 2 {
		var event struct {
			Type    string `json:"type"`
			Payload struct {
				At time.Time `json:"at"`
			} `json:"payload"`
		}
		if err := conn.ReadJSON(&event); err != nil {
			t.Fatalf("%d measurements: %v", len(seen), err)
		}
		if event.Type == "system.metrics" && !event.Payload.At.IsZero() {
			seen[event.Payload.At] = true
		}
	}
}
