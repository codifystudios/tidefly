package jobs

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/models"
	"github.com/codifystudios/tidefly/internal/plane/nodes"
	"github.com/codifystudios/tidefly/internal/plane/notification"
	"github.com/codifystudios/tidefly/internal/plane/platform/eventbus"
	"github.com/riverqueue/river"
)

type stopTracker struct {
	mu   sync.Mutex
	seen map[string]time.Time
}

func newStopTracker() *stopTracker {
	return &stopTracker{seen: make(map[string]time.Time)}
}

// stopGrace is how long the stop event may take to follow the die event.
const stopGrace = 3 * time.Second

func (t *stopTracker) record(containerID string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.seen[containerID] = time.Now()
}

func (t *stopTracker) wasRecentlyStopped(containerID string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	ts, ok := t.seen[containerID]
	if !ok {
		return false
	}
	delete(t.seen, containerID)
	return time.Since(ts) < 2*stopGrace
}

// The labels the plane puts on an event of a worker. Whatever the worker sent
// under these names is replaced.
const (
	labelServerID   = "tidefly.server-id"
	labelServerName = "tidefly.server"
)

func (s *Server) watchContainerEvents(ctx context.Context) {
	s.log.Info("jobs", "container event watcher started")
	// Events that happen while a worker is away are lost, the reconciler sees
	// what they did.
	s.nodes.Watch(ctx, func(ctx context.Context, server nodes.Server) {
		if err := s.watchOnce(ctx, server); err != nil && ctx.Err() == nil {
			s.log.Warnw("jobs", "event watcher disconnected", "server", server.Name, "err", err)
		}
	})
	s.log.Info("jobs", "container event watcher stopped")
}

func (s *Server) watchOnce(ctx context.Context, server nodes.Server) error {
	eventCh, errCh := server.Runtime.EventStream(ctx)
	for {
		select {
		case <-ctx.Done():
			return nil
		case err := <-errCh:
			return err
		case event, ok := <-eventCh:
			if !ok {
				return fmt.Errorf("event channel closed")
			}
			if event.Labels == nil {
				event.Labels = map[string]string{}
			}
			event.Labels[labelServerID], event.Labels[labelServerName] = server.ID, server.Name
			s.handleContainerEvent(ctx, event)
		}
	}
}

// shown is the name of the container, with its server if that is a worker.
func shown(event runtime.ContainerEvent) string {
	if server := event.Labels[labelServerName]; server != "" {
		return event.Name + " on " + server
	}
	return event.Name
}

func (s *Server) handleContainerEvent(ctx context.Context, event runtime.ContainerEvent) {
	// What else runs on the server is none of Tidefly's business.
	if event.Name == "" || !runtime.Owned(event.Labels) {
		return
	}
	if e, ok := eventbus.RuntimeEvent(event); ok {
		s.system.bus.Publish(e)
	}

	switch event.Type {
	case runtime.EventCreate:
		s.system.log.ContainerEvent("INFO", event.ContainerID, shown(event), fmt.Sprintf("container created (image: %s)", event.Image), "")
	case runtime.EventStart:
		s.system.log.ContainerEvent("INFO", event.ContainerID, shown(event), "container started", "")
	case runtime.EventRestart:
		s.system.log.ContainerEvent("INFO", event.ContainerID, shown(event), "container restarted", "")
	case runtime.EventUnpause:
		s.system.log.ContainerEvent("INFO", event.ContainerID, shown(event), "container unpaused", "")
	case runtime.EventDestroy:
		s.system.log.ContainerEvent("INFO", event.ContainerID, shown(event), "container removed", "")
	case runtime.EventPause:
		s.system.log.ContainerEvent("WARN", event.ContainerID, shown(event), "container paused", "")
	case runtime.EventStop:
		s.system.log.ContainerEvent("INFO", event.ContainerID, shown(event), "container stopped", "")
		s.stops.record(event.ContainerID)
	case runtime.EventKill:
		// Only a signal that was sent, and images choose their own stop signal.
		// Whether the container ended, and why, shows when it dies.
		s.system.log.ContainerEvent("INFO", event.ContainerID, shown(event), fmt.Sprintf("container signaled (signal: %s)", event.Labels["signal"]), "")
	case runtime.EventDie:
		exitCode := event.Labels["exitCode"]
		if exitCode == "0" {
			s.system.log.ContainerEvent("INFO", event.ContainerID, shown(event), fmt.Sprintf("container exited (exitCode=%s)", exitCode), "")
			return
		}
		// A stop reports after the container died.
		time.AfterFunc(stopGrace, func() { s.handleExit(ctx, event) })
	case runtime.EventOOM:
		s.system.log.ContainerEvent("ERROR", event.ContainerID, shown(event), "container OOM — self-healing queued", "")
		s.notifyOOM(ctx, event)
		s.enqueueHeal(ctx, event)
	}
}

// handleExit heals a container that died without being stopped.
func (s *Server) handleExit(ctx context.Context, event runtime.ContainerEvent) {
	if ctx.Err() != nil {
		return
	}
	exitCode := event.Labels["exitCode"]
	if s.stops.wasRecentlyStopped(event.ContainerID) {
		s.system.log.ContainerEvent("INFO", event.ContainerID, shown(event), fmt.Sprintf("container stopped (exitCode=%s)", exitCode), "")
		return
	}
	s.system.log.ContainerEvent("WARN", event.ContainerID, shown(event), fmt.Sprintf("container exited unexpectedly (exitCode=%s) — self-healing queued", exitCode), "")
	s.maybeNotify(ctx, event, models.SeverityWarn, fmt.Sprintf("container %q exited — attempting recovery", shown(event)))
	s.enqueueHeal(ctx, event)
}

func (s *Server) maybeNotify(ctx context.Context, event runtime.ContainerEvent, severity models.NotificationSeverity, msg string) {
	if s.system.notifSvc == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		var settings models.SystemSettings
		if err := s.system.db.WithContext(ctx).First(&settings).Error; err != nil || !settings.NotifyOnContainerDown {
			return
		}
		_ = s.system.notifSvc.Upsert(ctx, event.ContainerID, shown(event), severity, msg)
		if s.svc.notifier != nil && settings.ExternalNotificationsEnabled {
			level := "warning"
			if severity == models.SeverityError || severity == models.SeverityFatal {
				level = "error"
			}
			s.svc.notifier.Send(ctx, notification.Event{
				Title:   fmt.Sprintf("[%s] %s", strings.ToUpper(string(severity)), shown(event)),
				Message: msg,
				Level:   level,
			})
		}
	}()
}

func (s *Server) notifyOOM(ctx context.Context, event runtime.ContainerEvent) {
	msg := fmt.Sprintf("container %q ran out of memory — attempting recovery", shown(event))
	if s.system.notifSvc != nil {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = s.system.notifSvc.Upsert(ctx, event.ContainerID, shown(event), models.SeverityError, msg)
		}()
	}
	if s.svc.notifier != nil {
		go func() {
			s.svc.notifier.Send(context.Background(), notification.Event{
				Title:   fmt.Sprintf("[OOM] %s", shown(event)),
				Message: msg,
				Level:   "error",
			})
		}()
	}
}

func (s *Server) enqueueHeal(ctx context.Context, event runtime.ContainerEvent) {
	serviceName := event.Labels["tidefly.service"]
	if serviceName == "" {
		serviceName = deriveServiceName(event.Name)
	}
	s.log.Info("jobs", fmt.Sprintf("event watcher: %s on %q → enqueuing heal", event.Type, event.Name))

	healCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	_, err := s.river.Insert(healCtx, HealArgs{
		ServiceName: serviceName,
		ContainerID: event.ContainerID,
		Reason:      string(event.Type),
		WorkerID:    event.Labels[labelServerID],
	}, &river.InsertOpts{
		Queue:    queueCritical,
		Priority: 1,
		UniqueOpts: river.UniqueOpts{
			ByArgs:  true,
			ByQueue: true,
		},
	})
	if err != nil {
		s.log.Warnw("jobs", "failed to enqueue heal", "service", serviceName, "err", err)
	}
}

func deriveServiceName(containerName string) string {
	for _, suffix := range []string{"-green", "-blue"} {
		if before, ok := strings.CutSuffix(containerName, suffix); ok {
			return before
		}
	}
	return containerName
}

type WebhookArgs struct {
	WebhookID  string `json:"webhook_id"`
	DeliveryID string `json:"delivery_id"`
	Payload    struct {
		Branch string `json:"branch"`
		Tag    string `json:"tag"`
		Commit string `json:"commit"`
	} `json:"payload"`
}

func (WebhookArgs) Kind() string { return "webhook:deploy" }
