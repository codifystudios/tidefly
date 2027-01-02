package eventbus_test

import (
	"testing"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/platform/eventbus"
)

func TestRuntimeEventsForTheDashboard(t *testing.T) {
	for kind, want := range map[runtime.ContainerEventType]string{
		runtime.EventStart:   eventbus.EventContainerUpdated,
		runtime.EventDie:     eventbus.EventContainerUpdated,
		runtime.EventCreate:  eventbus.EventContainerUpdated,
		runtime.EventDestroy: eventbus.EventContainerDeleted,
		// A signal, and what Podman says before the container died.
		runtime.EventKill:    "",
		runtime.EventRestart: "",
		runtime.EventOOM:     "",
	} {
		e, ok := eventbus.RuntimeEvent(runtime.ContainerEvent{Type: kind, ContainerID: "abc"})
		if e.Type != want || ok != (want != "") {
			t.Errorf("%s = %q, want %q", kind, e.Type, want)
		}
		if ok && e.Topic != eventbus.TopicContainers {
			t.Errorf("%s goes to %q", kind, e.Topic)
		}
	}
}
