package dbaccess

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strconv"
	"time"

	"github.com/codifystudios/tidefly/internal/plane/gateway"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/manifest"
	"github.com/codifystudios/tidefly/internal/plane/models"
	"github.com/codifystudios/tidefly/internal/workerlink"
)

// A worker that hangs must not hold up the other databases for long.
const workerWait = 5 * time.Second

// workerView is what a worker answered in one pass of Reconcile.
type workerView struct {
	rt         runtime.Runtime
	containers []runtime.Container
	err        error
}

// server returns the runtime of the server the database is on, with its
// containers. local are those of the plane.
func (m *Manager) server(
	ctx context.Context, svc *models.Service, local []runtime.Container,
) (runtime.Runtime, []runtime.Container, error) {
	if svc.WorkerID == "" {
		return m.rt, local, nil
	}
	v, ok := m.asked[svc.WorkerID]
	if !ok {
		v = m.ask(ctx, svc.WorkerID)
		m.asked[svc.WorkerID] = v
	}
	return v.rt, v.containers, v.err
}

func (m *Manager) ask(ctx context.Context, workerID string) workerView {
	if m.opts.Worker == nil {
		return workerView{err: errors.New("no workers")}
	}
	ctx, cancel := context.WithTimeout(ctx, workerWait)
	defer cancel()
	rt, err := m.opts.Worker(ctx, workerID)
	if err != nil {
		return workerView{err: err}
	}
	containers, err := rt.ListAllContainers(ctx)
	return workerView{rt, containers, err}
}

// revoked says whether the worker of a database is gone for good.
func (m *Manager) revoked(ctx context.Context, workerID string) bool {
	var n int64
	err := m.db.WithContext(ctx).Model(&models.WorkerNode{}).
		Where("id = ? AND status <> ?", workerID, models.WorkerStatusRevoked).Count(&n).Error
	// Not knowing closes nothing.
	return err == nil && n == 0
}

// database returns the running container the gateway of a database reaches: on
// the plane one of the serving slot, on a worker the one that publishes its port.
func database(svc *models.Service, containers []runtime.Container) (runtime.Container, bool) {
	for _, c := range containers {
		if c.Labels[runtime.LabelServiceID] != svc.ID.String() ||
			runtime.MapStatus(c.State) != runtime.StatusRunning {
			continue
		}
		if svc.WorkerID == "" && c.Labels[manifest.LabelSlot] == svc.ActiveSlotName {
			return c, true
		}
		if svc.WorkerID != "" && len(svc.WorkerPorts) > 0 &&
			c.Labels[workerlink.LabelHostPort] == strconv.Itoa(int(svc.WorkerPorts[0])) {
			return c, true
		}
	}
	return runtime.Container{}, false
}

// tunnel points the Config of a gateway at the agent of the worker.
func (m *Manager) tunnel(ctx context.Context, svc *models.Service, c *gateway.Config) error {
	if len(svc.WorkerPorts) == 0 {
		return errors.New("the database has no port on its worker yet")
	}
	var worker models.WorkerNode
	if err := m.db.WithContext(ctx).First(&worker, "id = ?", svc.WorkerID).Error; err != nil {
		return fmt.Errorf("load worker: %w", err)
	}
	if worker.LastSeenIP == "" || m.opts.Link == nil {
		return errors.New("the address of the worker is not known")
	}
	id := svc.ID.String()
	m.stateMu.Lock()
	link, ok := m.links[id]
	if !ok {
		link = m.opts.Link(id, workerlink.GatewayName(id))
		m.links[id] = link
	}
	m.stateMu.Unlock()
	own, err := link()
	if err != nil {
		return err
	}
	c.Backend = net.JoinHostPort(worker.LastSeenIP, strconv.Itoa(workerlink.Port))
	c.Worker = &gateway.Tunnel{
		ServerName: workerlink.ServerName(svc.WorkerID, int(svc.WorkerPorts[0])),
		Cert:       own.CertPEM, Key: own.KeyPEM, CA: own.CAPEM,
	}
	return nil
}
