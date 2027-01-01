// Package dbaccess opens databases to the outside through a gateway container
// of their own and takes it away again.
package dbaccess

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/codifystudios/tidefly/internal/plane/gateway"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime/remote"
	"github.com/codifystudios/tidefly/internal/plane/manifest"
	"github.com/codifystudios/tidefly/internal/plane/models"
	"github.com/codifystudios/tidefly/internal/plane/platform/ca"
)

// Labels of a gateway. It does not carry those of its service: it would count
// as a replica of the database.
const (
	LabelGateway = "tidefly.gateway"
	labelPort    = "tidefly.gateway.port"
	labelBuild   = "tidefly.gateway.build"
)

const every = 3 * time.Second

// Options say how gateways are made.
type Options struct {
	// Unavailable says why no database can be opened here, empty if it can.
	Unavailable string
	// ACMEFile is where Traefik stores its certificates.
	ACMEFile string
	// Plane is where a gateway reaches this process.
	Plane string
	// Image returns the image of the plane, which gateways run as well.
	Image func(context.Context) (string, error)
	// Build tells versions of the plane apart, so that gateways follow updates.
	Build string
	// Worker returns the runtime of a worker.
	Worker func(ctx context.Context, workerID string) (runtime.Runtime, error)
	// Link gives the certificate a gateway shows the agent of a worker.
	Link func(serviceID, name string) func() (ca.Link, error)
}

// Manager keeps the gateways in line with the services.
type Manager struct {
	db     *gorm.DB
	rt     runtime.Runtime
	opts   Options
	hidden func(context.Context) bool

	// mu lets only one reconciliation run.
	mu    sync.Mutex
	taken map[int]bool

	stateMu sync.Mutex
	states  map[string]manifest.DatabaseAccess
	reports map[string]string
	links   map[string]func() (ca.Link, error)
	// asked holds the answers of the workers, guarded by mu.
	asked map[string]workerView
}

func New(db *gorm.DB, rt runtime.Runtime, opts Options) *Manager {
	return &Manager{
		db: db, rt: rt, opts: opts, hidden: runtime.Rootless(rt),
		taken: map[int]bool{}, states: map[string]manifest.DatabaseAccess{}, reports: map[string]string{},
		links: map[string]func() (ca.Link, error){},
	}
}

// Run reconciles until ctx ends.
func (m *Manager) Run(ctx context.Context) {
	for {
		if err := m.Reconcile(ctx); err != nil && ctx.Err() == nil {
			slog.Warn("database access", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(every):
		}
	}
}

// Refusal says why the service cannot be opened as a database, empty if it can.
func (m *Manager) Refusal(svc *models.Service) string {
	return m.opts.Unavailable
}

// Access tells how far the opening of a database got.
func (m *Manager) Access(serviceID string) manifest.DatabaseAccess {
	m.stateMu.Lock()
	defer m.stateMu.Unlock()
	if a, ok := m.states[serviceID]; ok {
		return a
	}
	return manifest.DatabaseAccess{State: manifest.AccessClosed}
}

// wanted is a database that has to be reachable.
type wanted struct {
	svc    models.Service
	expose manifest.ExposeSpec
}

// wanted returns what the service asks for, false for no open database.
func (m *Manager) wanted(ctx context.Context, svc models.Service) (wanted, bool) {
	var sm manifest.ServiceManifest
	if svc.Status == models.ServiceStatusStopped || json.Unmarshal([]byte(svc.ManifestJSON), &sm) != nil {
		return wanted{}, false
	}
	e := sm.Spec.Expose
	if e == nil || e.Protocol != manifest.ProtocolMySQL || e.Domain == "" || m.Refusal(&svc) != "" {
		return wanted{}, false
	}
	if svc.WorkerID != "" && m.revoked(ctx, svc.WorkerID) {
		return wanted{}, false
	}
	// A list that cannot be checked closes the database.
	if len(e.Allow) > 0 && m.hidden(ctx) {
		return wanted{}, false
	}
	if e.Port == 0 {
		e.Port = manifest.MySQLPort
	}
	return wanted{svc: svc, expose: *e}, true
}

func (m *Manager) services(ctx context.Context) ([]models.Service, error) {
	var services []models.Service
	err := m.db.WithContext(ctx).
		Where("manifest_service = ? AND manifest_json LIKE ?", true, `%"mysql"%`).
		Find(&services).Error
	return services, err
}

// Reconcile starts the gateways that are missing and removes every other one.
func (m *Manager) Reconcile(ctx context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	services, err := m.services(ctx)
	if err != nil {
		return err
	}
	// The gateways are internal, which the other list leaves out.
	containers, err := m.rt.ListAllContainers(ctx)
	if err != nil {
		return fmt.Errorf("list containers: %w", err)
	}
	gateways := map[string]runtime.Container{}
	for _, c := range containers {
		if id := c.Labels[LabelGateway]; id != "" {
			gateways[id] = c
		}
	}

	m.asked = map[string]workerView{}
	states := map[string]manifest.DatabaseAccess{}
	keep := map[string]bool{}
	var problems []error
	for _, svc := range services {
		w, ok := m.wanted(ctx, svc)
		if !ok {
			continue
		}
		id := svc.ID.String()
		keep[id] = true
		state, err := m.open(ctx, w, containers, gateways)
		if err != nil {
			problems = append(problems, fmt.Errorf("%s: %w", svc.Name, err))
			state.State = manifest.AccessFailed
		}
		states[id] = state
	}
	for id, c := range gateways {
		if keep[id] {
			continue
		}
		if err := m.rt.DeleteContainer(ctx, c.ID, true); err != nil {
			problems = append(problems, fmt.Errorf("close %s: %w", c.Name, err))
			states[id] = manifest.DatabaseAccess{State: manifest.AccessClosing}
		}
	}
	m.stateMu.Lock()
	m.states = states
	m.stateMu.Unlock()
	return errors.Join(append(problems, m.prune(ctx))...)
}

// prune frees the ports of services that are gone.
func (m *Manager) prune(ctx context.Context) error {
	return m.db.WithContext(ctx).
		Where("service_id NOT IN (?)", m.db.Model(&models.Service{}).Select("id")).
		Delete(&models.DatabasePort{}).Error
}

func (m *Manager) open(
	ctx context.Context, w wanted, containers []runtime.Container, gateways map[string]runtime.Container,
) (manifest.DatabaseAccess, error) {
	id := w.svc.ID.String()
	row, err := portOf(ctx, m.db, w.svc.ID, m.taken)
	if err != nil {
		return manifest.DatabaseAccess{}, err
	}
	state := manifest.DatabaseAccess{Address: net.JoinHostPort(w.expose.Domain, strconv.Itoa(row.Port))}
	if w.svc.PublicURL != state.Address {
		if err := m.db.WithContext(ctx).Model(&w.svc).Update("public_url", state.Address).Error; err != nil {
			return state, err
		}
	}

	existing, found := gateways[id]
	rt, containers, err := m.server(ctx, &w.svc, containers)
	if err != nil {
		// A worker that is away: a running gateway stays and reconnects.
		slog.Debug("database on a worker", "service", w.svc.Name, "error", err)
		state.State = manifest.AccessDown
		return state, nil
	}

	// Without the certificate the gateway could not tell the database from
	// another container, so nothing listens. It may still be starting.
	if err := m.refreshCert(ctx, rt, w, &row, containers); err != nil && row.Cert == "" {
		slog.Debug("database certificate", "service", w.svc.Name, "error", err)
		state.State = manifest.AccessUnverified
		if errors.Is(err, remote.ErrUnsupported) {
			state.State = manifest.AccessOutdated
		}
		return state, nil
	}

	current := found && runtime.MapStatus(existing.State) == runtime.StatusRunning &&
		existing.Labels[labelPort] == strconv.Itoa(row.Port) && existing.Labels[labelBuild] == m.opts.Build
	if current {
		state.State = m.reported(id)
		return state, nil
	}
	// Nothing listens before there is a certificate to show.
	if _, _, err := certificate(m.opts.ACMEFile, w.expose.Domain); err != nil {
		state.State = manifest.AccessWaiting
		return state, nil
	}
	// The database of a worker is reached from the proxy network.
	network := manifest.ProxyNetwork
	if w.svc.WorkerID == "" {
		network, err = m.networkOf(ctx, id, containers)
	}
	if err != nil || network == "" {
		state.State = manifest.AccessDown
		return state, err
	}
	if found {
		if err := m.rt.DeleteContainer(ctx, existing.ID, true); err != nil {
			return state, err
		}
	}
	state.State = manifest.AccessStarting
	return state, m.start(ctx, row, network)
}

// networkOf returns the network the database is on, empty while it has no
// container.
func (m *Manager) networkOf(ctx context.Context, id string, containers []runtime.Container) (string, error) {
	for _, c := range containers {
		if c.Labels["tidefly.service-id"] != id {
			continue
		}
		full, err := m.rt.GetContainer(ctx, c.ID)
		if err != nil {
			return "", err
		}
		if n := projectNetwork(full.Networks); n != "" {
			return n, nil
		}
	}
	return "", nil
}

// projectNetwork picks the network of the project from those of a database,
// not the proxy network, and not the one of its stack: that is removed with the
// service while a gateway may still be on it.
func projectNetwork(networks []string) string {
	rank := func(n string) int {
		switch {
		case n == manifest.ProxyNetwork:
			return 1
		case strings.HasPrefix(n, "tidefly_stack_"):
			return 2
		}
		return 0
	}
	if len(networks) == 0 {
		return ""
	}
	return slices.MinFunc(networks, func(a, b string) int { return cmp.Or(rank(a)-rank(b), strings.Compare(a, b)) })
}

func (m *Manager) start(ctx context.Context, row models.DatabasePort, network string) error {
	image, err := m.opts.Image(ctx)
	if err != nil {
		return fmt.Errorf("image of the plane: %w", err)
	}
	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		return err
	}
	token := hex.EncodeToString(secret)
	if err := m.db.WithContext(ctx).Model(&row).Update("token_hash", hashOf(token)).Error; err != nil {
		return err
	}
	id := row.ServiceID.String()
	// What the gateway before this one said no longer holds.
	m.stateMu.Lock()
	delete(m.reports, id)
	m.stateMu.Unlock()
	name := "tidefly_gateway_" + id
	port, _ := strconv.Atoi(gateway.Port)
	spec := runtime.ContainerSpec{
		Name:  name,
		Image: image,
		Args:  []string{gateway.Flag},
		Env:   []string{gateway.EnvURL + "=" + m.opts.Plane, gateway.EnvToken + "=" + token},
		Ports: []runtime.PortBinding{{HostPort: strconv.Itoa(row.Port), ContainerPort: port, Protocol: "tcp", IPv6: true}},
		Labels: map[string]string{
			"tidefly.internal": "true", LabelGateway: id,
			labelPort: strconv.Itoa(row.Port), labelBuild: m.opts.Build,
		},
		// The image checks the health of a plane, which this is not.
		Healthcheck: &runtime.Healthcheck{Test: []string{"NONE"}},
		Restart:     "unless-stopped",
		Network:     network,
		Resources:   runtime.Resources{Memory: 128 << 20},
	}
	// The proxy network reaches the plane and keeps the addresses of IPv6 clients.
	if network != manifest.ProxyNetwork {
		spec.Expose = &runtime.NetworkLink{Network: manifest.ProxyNetwork, Alias: name}
	}
	err = m.rt.CreateContainer(ctx, spec)
	if err == nil {
		return nil
	}
	if !errors.Is(err, runtime.ErrNameTaken) {
		_ = m.rt.DeleteContainer(context.WithoutCancel(ctx), name, true)
	}
	// Something that is not Tidefly's listens there: the next round takes another.
	if runtime.PortTaken(err) {
		m.taken[row.Port] = true
	}
	return err
}

func hashOf(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func (m *Manager) reported(id string) string {
	m.stateMu.Lock()
	defer m.stateMu.Unlock()
	switch m.reports[id] {
	case gateway.StateOK:
		return manifest.AccessOpen
	case gateway.StateNoTLS:
		return manifest.AccessNoTLS
	case gateway.StateUntrusted:
		return manifest.AccessUntrusted
	case gateway.StateDown:
		return manifest.AccessDown
	}
	return manifest.AccessStarting
}

func (m *Manager) report(id uuid.UUID, state string) {
	m.stateMu.Lock()
	defer m.stateMu.Unlock()
	if state != "" {
		m.reports[id.String()] = state
	}
}

// ACMEFile is the storage of the certificate resolver the routes use.
func ACMEFile(dir string, staging bool) string {
	if staging {
		return filepath.Join(dir, "acme-staging.json")
	}
	return filepath.Join(dir, "acme.json")
}
