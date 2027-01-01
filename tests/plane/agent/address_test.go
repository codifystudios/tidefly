package agent_test

import (
	"testing"

	"github.com/codifystudios/tidefly/internal/plane/agent"
)

func TestWhereAWorkerIsReached(t *testing.T) {
	const peer, local, inside = "203.0.113.5", "192.168.1.20", "10.89.1.3"
	for name, c := range map[string]struct {
		given, local, peer string
		hidden             bool
		want               string
	}{
		"as it connects":                  {local: local, peer: peer, want: peer},
		"a plane that hides addresses":    {local: local, peer: inside, hidden: true, want: local},
		"an agent without an address":     {peer: inside, hidden: true, want: inside},
		"an agent on the host of a plane": {local: "127.0.0.1", peer: inside, hidden: true, want: inside},
		"an old or odd local address":     {local: "x/y", peer: inside, hidden: true, want: inside},
		"an address set by hand":          {given: "198.51.100.7", local: local, peer: peer, hidden: true, want: "198.51.100.7"},
		"an IPv6 address set by hand":     {given: "2001:db8::7", peer: peer, want: "2001:db8::7"},
		"a name set by hand":              {given: "worker1.example.com", peer: peer, want: "worker1.example.com"},
		"more than a name":                {given: "evil.test/path", peer: peer, want: peer},
		"a port":                          {given: "evil.test:80", peer: peer, want: peer},
		"a zone set by hand":              {given: "2001:db8::7%x/path", peer: peer, want: peer},
		"a zone in the local address":     {local: "2001:db8::7%x/path", peer: inside, hidden: true, want: inside},
	} {
		if got := agent.Address(c.given, c.local, c.peer, c.hidden); got != c.want {
			t.Errorf("%s: %s, want %s", name, got, c.want)
		}
	}
}
