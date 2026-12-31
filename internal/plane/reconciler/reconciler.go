package reconciler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/codifystudios/tidefly/internal/plane/infra/ingress"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/manifest"
	"github.com/codifystudios/tidefly/internal/plane/models"
	"github.com/codifystudios/tidefly/internal/plane/nodes"
	"github.com/codifystudios/tidefly/internal/plane/notification"
	applogger "github.com/codifystudios/tidefly/internal/plane/platform/logger"
	"github.com/codifystudios/tidefly/internal/plane/rollout"
	"github.com/codifystudios/tidefly/internal/plane/secret"
)

const (
	loopInterval     = 30 * time.Second
	healDelay        = 2 * time.Second
	healthTimeout    = 60 * time.Second
	stuckDeployAfter = 10 * time.Minute
	colLastError     = "last_error"
)

type Action string

const (
	ActionNoop      Action = "noop"
	ActionHeal      Action = "heal"
	ActionScaleUp   Action = "scale_up"
	ActionScaleDown Action = "scale_down"
	ActionUpdate    Action = "update"
)

type Delta struct {
	ServiceID   string
	ServiceName string
	Action      Action
	Reason      string
}

// Reconciler is the Kubernetes-style control loop.
// Every 30s it compares desired state (ManifestJSON) against
// actual state (running containers) and acts on any delta.
type Reconciler struct {
	db      *gorm.DB
	nodes   *nodes.Nodes
	ingress ingress.Adapter
	notif   *notification.Service
	locks   *rollout.Locks
	env     *secret.Store
	log     *applogger.Logger
	// Workers whose last round is still running.
	busy sync.Map
}

func New(
	db *gorm.DB,
	n *nodes.Nodes,
	ing ingress.Adapter,
	notif *notification.Service,
	log *applogger.Logger,
	locks *rollout.Locks,
	env *secret.Store,
) *Reconciler {
	return &Reconciler{db: db, nodes: n, ingress: ing, notif: notif, log: log, locks: locks, env: env}
}

// Run starts the reconcile loop — blocks until ctx canceled.
func (r *Reconciler) Run(ctx context.Context) error {
	r.log.Info("reconciler", "starting (interval: 30s)")
	ticker := time.NewTicker(loopInterval)
	defer ticker.Stop()

	r.reconcileAll(ctx)

	for {
		select {
		case <-ctx.Done():
			r.log.Info("reconciler", "stopping")
			return nil
		case <-ticker.C:
			r.reconcileAll(ctx)
		}
	}
}

func (r *Reconciler) reconcileAll(ctx context.Context) {
	var services []models.Service
	if err := r.db.WithContext(ctx).
		Where("manifest_service = ? AND status NOT IN ?", true, []models.ServiceStatus{
			models.ServiceStatusStopped,
			models.ServiceStatusDeploying,
		}).Find(&services).Error; err != nil {
		r.log.Error("reconciler", "list manifest failed", err)
		return
	}
	if len(services) == 0 {
		return
	}

	byNode := map[string][]*models.Service{}
	for i := range services {
		byNode[services[i].WorkerID] = append(byNode[services[i].WorkerID], &services[i])
	}
	for workerID, svcs := range byNode {
		if workerID == "" {
			continue
		}
		// A slow worker must not hold up the plane or the other workers.
		if _, running := r.busy.LoadOrStore(workerID, true); running {
			continue
		}
		go func() {
			defer r.busy.Delete(workerID)
			r.reconcileNode(ctx, workerID, svcs)
		}()
	}
	if svcs := byNode[""]; len(svcs) > 0 {
		r.reconcileNode(ctx, "", svcs)
	}
}

// reconcileNode reconciles the services of one server.
func (r *Reconciler) reconcileNode(ctx context.Context, workerID string, services []*models.Service) {
	rt, err := r.nodes.Runtime(ctx, workerID)
	if err != nil {
		// A worker that is away for a moment likely still runs its services.
		r.log.Info("reconciler", fmt.Sprintf("skipping %d service(s): %v", len(services), err))
		return
	}
	for _, svc := range services {
		r.converge(ctx, rt, svc.ID)
	}
}

// converge brings one service to what its manifest says. A service someone else
// works on waits for the next round.
func (r *Reconciler) converge(ctx context.Context, rt runtime.Runtime, serviceID uuid.UUID) {
	unlock, ok := r.locks.TryLock(serviceID.String())
	if !ok {
		return
	}
	// A background update takes the lock with it.
	defer func() {
		if unlock != nil {
			unlock()
		}
	}()

	// A failed list must not look like a server without containers.
	containers, err := rt.ListContainers(ctx, true)
	if err != nil {
		r.log.Error("reconciler", "list containers failed", err)
		return
	}
	// Read after the list: a stop is recorded before it happens, so a container
	// listed as stopped on purpose shows here.
	var svc models.Service
	if err := r.db.WithContext(ctx).First(&svc, "id = ?", serviceID).Error; err != nil {
		return
	}
	if svc.Status == models.ServiceStatusDeploying || svc.Status == models.ServiceStatusStopped {
		return
	}
	// A restart may have changed the ports.
	if err := manifest.SavePorts(ctx, r.db, &svc, containers); err != nil {
		r.log.Error("reconciler", "save ports", err)
	}
	current, stale := manifest.Slots(&svc, indexByService(containers)[svc.Name])
	for _, c := range stale {
		r.log.Info("reconciler", fmt.Sprintf("removing %q, its slot does not serve %q", c.Name, svc.Name))
		if err := rollout.Retire(ctx, r.db, rt, &svc, c.ID); err != nil {
			r.log.Error("reconciler", fmt.Sprintf("remove %q", c.Name), err)
		}
	}
	if later := r.reconcileOne(ctx, rt, &svc, current); later != nil {
		release := unlock
		unlock = nil
		go func() {
			defer release()
			later()
		}()
	}
}

// reconcileOne acts on the difference between a service and its containers. What
// takes long comes back to be run beside the round.
func (r *Reconciler) reconcileOne(
	ctx context.Context, rt runtime.Runtime, svc *models.Service, actual []runtime.Container,
) (later func()) {
	resolved, err := r.resolve(ctx, svc)
	if err != nil {
		r.log.Error("reconciler", fmt.Sprintf("manifest of %q", svc.Name), err)
	}
	if resolved == nil {
		return nil
	}
	delta := r.diff(svc, resolved, actual)
	if delta.Action == ActionNoop {
		return nil
	}
	if r.leftDown(ctx, rt, svc, delta, manifest.Up(actual, svc.Name), actual) {
		return nil
	}
	if len(actual) == 0 && r.heldBack(ctx, rt, svc, resolved.DependsOn) {
		return nil
	}
	// Before anything would replace or multiply a container that keeps failing.
	replaces := delta.Action == ActionHeal || delta.Action == ActionScaleUp
	if replaces && r.limited(ctx, rt, svc, resolved, actual) {
		return nil
	}

	r.log.Info("reconciler", fmt.Sprintf("service=%q action=%s reason=%s", svc.Name, delta.Action, delta.Reason))

	switch delta.Action {
	case ActionHeal:
		if err := r.heal(ctx, rt, svc, resolved); err != nil {
			r.log.Error("reconciler", fmt.Sprintf("heal %q", svc.Name), err)
		}
	case ActionScaleUp:
		if err := rollout.AddReplica(ctx, r.db, rt, svc, resolved); err != nil {
			r.log.Error("reconciler", fmt.Sprintf("scale up of %q", svc.Name), err)
		}
	case ActionScaleDown:
		if err := rollout.RemoveReplica(ctx, r.db, rt, svc, actual); err != nil {
			r.log.Error("reconciler", fmt.Sprintf("scale down of %q", svc.Name), err)
		}
	case ActionUpdate:
		if resolved.Scaling.Strategy != "blue-green" {
			r.update(ctx, rt, svc, resolved)
			return nil
		}
		// Waiting for the new slot must not hold up the other services.
		r.db.Model(svc).Update("status", models.ServiceStatusDeploying)
		return func() { r.update(ctx, rt, svc, resolved) }
	}
	return nil
}

// serving returns the containers of the slot that serves the service.
func (r *Reconciler) serving(ctx context.Context, rt runtime.Runtime, svc *models.Service) ([]runtime.Container, error) {
	containers, err := rt.ListContainers(ctx, true)
	if err != nil {
		return nil, fmt.Errorf("list containers: %w", err)
	}
	current, _ := manifest.Slots(svc, indexByService(containers)[svc.Name])
	return current, nil
}

// resolve returns nil for a service without manifest. The secrets are those the
// service runs with.
func (r *Reconciler) resolve(ctx context.Context, svc *models.Service) (*manifest.ResolvedManifest, error) {
	if svc.ManifestJSON == "" {
		return nil, nil
	}
	var raw manifest.ServiceManifest
	if err := json.Unmarshal([]byte(svc.ManifestJSON), &raw); err != nil {
		return nil, err
	}
	resolved, err := manifest.Resolve(&raw)
	if err != nil {
		return nil, err
	}
	if _, err := r.env.Fill(ctx, svc, resolved, true); err != nil {
		return nil, err
	}
	return resolved, nil
}

func (r *Reconciler) diff(svc *models.Service, resolved *manifest.ResolvedManifest, actual []runtime.Container) Delta {
	base := Delta{ServiceID: svc.ID.String(), ServiceName: svc.Name}

	lowest, highest := manifest.ReplicaRange(resolved.Scaling)

	running := countRunning(actual)

	if running == 0 {
		return Delta{Action: ActionHeal, Reason: "no running containers", ServiceID: base.ServiceID, ServiceName: base.ServiceName}
	}

	if svc.HasImageDrift() {
		return Delta{
			Action:      ActionUpdate,
			Reason:      fmt.Sprintf("image digest changed (%s → %s)", shortDigest(svc.DeployedDigest), shortDigest(svc.RemoteDigest)),
			ServiceID:   base.ServiceID,
			ServiceName: base.ServiceName,
		}
	}

	if running < lowest {
		return Delta{
			Action:      ActionScaleUp,
			Reason:      fmt.Sprintf("replicas %d < desired %d", running, lowest),
			ServiceID:   base.ServiceID,
			ServiceName: base.ServiceName,
		}
	}
	if running > highest {
		return Delta{
			Action:      ActionScaleDown,
			Reason:      fmt.Sprintf("replicas %d > desired %d", running, highest),
			ServiceID:   base.ServiceID,
			ServiceName: base.ServiceName,
		}
	}

	if svc.Status == models.ServiceStatusDeploying && time.Since(svc.UpdatedAt) > stuckDeployAfter {
		return Delta{Action: ActionHeal, Reason: "stuck deploying >10m", ServiceID: base.ServiceID, ServiceName: base.ServiceName}
	}

	return Delta{Action: ActionNoop, ServiceID: base.ServiceID, ServiceName: base.ServiceName}
}

// heal replaces the containers of a service of which none is left.
func (r *Reconciler) heal(ctx context.Context, rt runtime.Runtime, svc *models.Service, resolved *manifest.ResolvedManifest) error {
	time.Sleep(healDelay)

	// The restart policy of the runtime may have been quicker.
	current, err := r.serving(ctx, rt, svc)
	if err != nil {
		return err
	}
	// Someone may have stopped it meanwhile.
	var now models.Service
	if err := r.db.WithContext(ctx).First(&now, "id = ?", svc.ID).Error; err != nil {
		return err
	}
	switch now.Status {
	case models.ServiceStatusStopped, models.ServiceStatusDeploying, models.ServiceStatusRestarting:
		return nil
	}
	if manifest.Up(current, svc.Name) > 0 {
		r.log.Info("reconciler", fmt.Sprintf("heal: %q already recovered", svc.Name))
		return r.db.Model(svc).Update("status", models.ServiceStatusRunning).Error
	}
	if r.limited(ctx, rt, &now, resolved, current) {
		return nil
	}
	if err := rollout.Recreate(ctx, r.db, rt, svc, resolved, nil); err != nil {
		r.db.Model(svc).Updates(map[string]any{"status": models.ServiceStatusFailed, colLastError: err.Error()})
		r.notify(ctx, svc.Name, models.SeverityError, fmt.Sprintf("self-heal FAILED for %q: %s — manual intervention required", svc.Name, err.Error()))
		return err
	}
	r.db.Model(svc).Updates(map[string]any{"status": models.ServiceStatusRunning, colLastError: ""})
	r.log.Info("reconciler", fmt.Sprintf("heal: %q recovered", svc.Name))
	r.notify(ctx, svc.Name, models.SeverityInfo, fmt.Sprintf("service %q recovered automatically", svc.Name))
	return nil
}

func (r *Reconciler) update(ctx context.Context, rt runtime.Runtime, svc *models.Service, resolved *manifest.ResolvedManifest) {
	r.log.Info("reconciler", fmt.Sprintf("update: %q strategy=%s", svc.Name, resolved.Scaling.Strategy))
	r.db.Model(svc).Update("status", models.ServiceStatusDeploying)

	// The same tag stands for another image now.
	var err error
	if resolved.Build == nil {
		err = rt.RefreshImage(ctx, resolved.Container.Image)
	}
	switch {
	case err != nil:
	case resolved.Scaling.Strategy == "blue-green":
		err = rollout.BlueGreen(ctx, r.db, rt, r.ingress, svc, resolved)
	default:
		err = r.rolling(ctx, rt, svc, resolved)
	}

	if err != nil {
		r.log.Error("reconciler", fmt.Sprintf("update failed for %q", svc.Name), err)
		r.db.Model(svc).Updates(map[string]any{"status": models.ServiceStatusFailed, colLastError: err.Error()})
		// An image that does not get healthy is not tried on every tick; the next
		// look at the registry reports it again.
		if errors.Is(err, manifest.ErrUnhealthy) {
			r.db.Model(svc).Update("remote_digest", "")
		}
		return
	}

	r.db.Model(svc).Updates(map[string]any{
		"status":           models.ServiceStatusRunning,
		"deployed_digest":  svc.RemoteDigest,
		"update_available": false,
		"update_source":    "",
		colLastError:       "",
	})
	r.notify(ctx, svc.Name, models.SeverityInfo, fmt.Sprintf("service %q updated to latest image", svc.Name))
}

func (r *Reconciler) notify(ctx context.Context, serviceName string, severity models.NotificationSeverity, msg string) {
	if r.notif == nil {
		return
	}
	go func() {
		nCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = r.notif.Upsert(nCtx, "reconciler:"+serviceName, serviceName, severity, msg)
	}()
}

func indexByService(containers []runtime.Container) map[string][]runtime.Container {
	m := make(map[string][]runtime.Container)
	for _, ct := range containers {
		if name := ct.Labels["tidefly.service"]; name != "" {
			m[name] = append(m[name], ct)
		}
	}
	return m
}

func countRunning(containers []runtime.Container) int {
	n := 0
	for _, ct := range containers {
		if ct.Status == runtime.StatusRunning {
			n++
		}
	}
	return n
}

func waitHealthy(ctx context.Context, rt runtime.Runtime, containerName string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		containers, err := rt.ListContainers(ctx, true)
		if err != nil {
			return err
		}
		for _, ct := range containers {
			if ct.Name != containerName {
				continue
			}
			switch ct.Status {
			case runtime.StatusRunning:
				return nil
			case runtime.StatusExited, runtime.StatusDead:
				return fmt.Errorf("container %q exited during startup", containerName)
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
	return fmt.Errorf("container %q did not become healthy within %s", containerName, timeout)
}

func shortDigest(d string) string {
	if len(d) > 19 {
		return d[7:19] + "…"
	}
	return d
}
