package traefik

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strconv"

	"gorm.io/gorm"

	"github.com/codifystudios/tidefly/internal/plane/models"
	"github.com/codifystudios/tidefly/internal/plane/platform/ca"
	"github.com/codifystudios/tidefly/internal/workerlink"
)

// ServersTransport is how Traefik speaks TLS with a server behind it.
type ServersTransport struct {
	ServerName   string        `json:"serverName"`
	RootCAs      []string      `json:"rootCAs"`
	Certificates []Certificate `json:"certificates"`
}

// Certificate takes the PEM text itself, not a file name.
type Certificate struct {
	CertFile string `json:"certFile"`
	KeyFile  string `json:"keyFile"`
}

type TCPServersTransport struct {
	TLS ServersTransport `json:"tls"`
}

// Weighted spreads over the replicas of a service on a worker, each of which
// needs a transport of its own.
type Weighted struct {
	Services []WeightedService `json:"services"`
}

type WeightedService struct {
	Name string `json:"name"`
}

// replica is one container of a service as Traefik reaches it: through the
// agent of its worker, which picks the container by the server name.
type replica struct {
	name, address string
	transport     ServersTransport
}

// replicas lists what Traefik can reach of a service on a worker, none where
// there is no encrypted way.
func (p *Provider) replicas(ctx context.Context, svc models.Service) ([]replica, error) {
	if p.link == nil || p.cfg.ProviderToken == "" || len(svc.WorkerPorts) == 0 {
		return nil, nil
	}
	var worker models.WorkerNode
	err := p.db.WithContext(ctx).First(&worker, "id = ?", svc.WorkerID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("traefik provider: load worker: %w", err)
	}
	if worker.LastSeenIP == "" || worker.Status == models.WorkerStatusRevoked {
		return nil, nil
	}
	link, err := p.link()
	if err != nil {
		return nil, fmt.Errorf("traefik provider: %w", err)
	}
	address := net.JoinHostPort(worker.LastSeenIP, strconv.Itoa(workerlink.Port))
	out := make([]replica, len(svc.WorkerPorts))
	for i, port := range svc.WorkerPorts {
		out[i] = replica{
			name:      fmt.Sprintf("worker-%s-%d", worker.ID, port),
			address:   address,
			transport: transportTo(link, worker.ID, int(port)),
		}
	}
	return out, nil
}

func transportTo(link ca.Link, workerID string, port int) ServersTransport {
	return ServersTransport{
		ServerName:   workerlink.ServerName(workerID, port),
		RootCAs:      []string{link.CAPEM},
		Certificates: []Certificate{{CertFile: link.CertPEM, KeyFile: link.KeyPEM}},
	}
}

func (p *Provider) addWorkerService(
	ctx context.Context, cfg *TraefikConfig, id string, svc models.Service,
) (bool, error) {
	replicas, err := p.replicas(ctx, svc)
	if err != nil || len(replicas) == 0 {
		return false, err
	}
	if cfg.HTTP.ServersTransports == nil {
		cfg.HTTP.ServersTransports = map[string]ServersTransport{}
	}
	var all []WeightedService
	for _, r := range replicas {
		cfg.HTTP.ServersTransports[r.name] = r.transport
		cfg.HTTP.Services[r.name] = Service{LoadBalancer: LoadBalancer{
			Servers: []Server{{URL: "https://" + r.address}}, ServersTransport: r.name,
		}}
		all = append(all, WeightedService{Name: r.name})
	}
	cfg.HTTP.Services[id] = Service{Weighted: &Weighted{Services: all}}
	return true, nil
}

func addWorkerTCPService(cfg *TCPConfig, id string, replicas []replica) {
	if cfg.ServersTransports == nil {
		cfg.ServersTransports = map[string]TCPServersTransport{}
	}
	var all []WeightedService
	for _, r := range replicas {
		cfg.ServersTransports[r.name] = TCPServersTransport{TLS: r.transport}
		cfg.Services[r.name] = TCPService{LoadBalancer: TCPLoadBalancer{
			Servers: []TCPServer{{Address: r.address, TLS: true}}, ServersTransport: r.name,
		}}
		all = append(all, WeightedService{Name: r.name})
	}
	cfg.Services[id] = TCPService{Weighted: &Weighted{Services: all}}
}
