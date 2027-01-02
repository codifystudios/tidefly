package testkit

import (
	"context"
	"maps"
	"slices"
	"time"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
)

// EventStream tells what Crash and Emit make happen.
func (r *Runtime) EventStream(ctx context.Context) (<-chan runtime.ContainerEvent, <-chan error) {
	events, errs := make(chan runtime.ContainerEvent, 16), make(chan error)
	r.mu.Lock()
	r.watchers = append(r.watchers, events)
	r.mu.Unlock()
	go func() {
		<-ctx.Done()
		r.mu.Lock()
		defer r.mu.Unlock()
		r.watchers = slices.DeleteFunc(r.watchers, func(c chan runtime.ContainerEvent) bool { return c == events })
		close(events)
		close(errs)
	}()
	return events, errs
}

// Watched reports whether somebody listens for events.
func (r *Runtime) Watched() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.watchers) > 0
}

// Emit reports something about a container to the listeners.
func (r *Runtime) Emit(kind runtime.ContainerEventType, name string, labels map[string]string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	all := map[string]string{}
	if c, ok := r.containers[name]; ok {
		for k, v := range c.Labels {
			all[k] = v
		}
	}
	for k, v := range labels {
		all[k] = v
	}
	// Each listener gets labels of its own, as a runtime reads them from its stream.
	for _, w := range r.watchers {
		w <- runtime.ContainerEvent{Type: kind, ContainerID: name, Name: name, Labels: maps.Clone(all), Time: time.Now()}
	}
}

// Crash lets the container end on its own.
func (r *Runtime) Crash(name string) {
	_ = r.change("Crash", name, runtime.StatusExited)
	r.Emit(runtime.EventDie, name, map[string]string{"exitCode": "1"})
}

// Use sets what every container and the host report to use, in percent.
func (r *Runtime) Use(cpu, memory, disk float64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.stats = runtime.Stats{CPUPercent: cpu, MemPercent: memory}
	r.host = runtime.SystemInfo{CPUPercent: cpu, MemPercent: memory, DiskPercent: disk}
}
