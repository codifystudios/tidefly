package traefik

import (
	"context"
	"fmt"
	"net"
	"strconv"

	"github.com/codifystudios/tidefly/internal/plane/models"
)

// TCPConfig holds the routes of services that do not speak HTTP. They share the
// HTTPS port: Traefik takes them apart by the name the TLS client asks for.
type TCPConfig struct {
	Routers  map[string]TCPRouter  `json:"routers"`
	Services map[string]TCPService `json:"services"`

	Middlewares       map[string]Middleware          `json:"middlewares,omitempty"`
	ServersTransports map[string]TCPServersTransport `json:"serversTransports,omitempty"`
}

type TCPRouter struct {
	Rule        string   `json:"rule"`
	Service     string   `json:"service"`
	EntryPoints []string `json:"entryPoints"`
	Middlewares []string `json:"middlewares,omitempty"`
	TLS         *TLS     `json:"tls"`
}

type TCPService struct {
	LoadBalancer TCPLoadBalancer `json:"loadBalancer,omitzero"`
	Weighted     *Weighted       `json:"weighted,omitempty"`
}

type TCPLoadBalancer struct {
	Servers          []TCPServer `json:"servers"`
	ServersTransport string      `json:"serversTransport,omitempty"`
}

type TCPServer struct {
	Address string `json:"address"`
	TLS     bool   `json:"tls,omitempty"`
}

// TLSConfig holds named TLS settings.
type TLSConfig struct {
	Options map[string]TLSOptions `json:"options"`
}

type TLSOptions struct {
	ALPNProtocols []string `json:"alpnProtocols"`
}

// tcpOptions name the TLS settings of the TCP routes. A client may announce its
// protocol, as libpq does since PostgreSQL 17, and Traefik refuses one it does
// not list: by default only those of the web.
const tcpOptions = "tidefly-tcp"

// addTCPRoute routes TLS connections for the domain to the service. Without a
// certificate there is no route: not in development, which has no TLS.
func (p *Provider) addTCPRoute(
	ctx context.Context, cfg *TraefikConfig, id, domain string, svc models.Service, port int,
) error {
	tls := p.tls()
	if tls == nil || port == 0 {
		return nil
	}
	// Found first, so that no empty map stays behind: Traefik refuses one.
	var replicas []replica
	if svc.WorkerID != "" {
		var err error
		if replicas, err = p.replicas(ctx, svc); err != nil || len(replicas) == 0 {
			return err
		}
	}
	if cfg.TCP == nil {
		cfg.TCP = &TCPConfig{Routers: map[string]TCPRouter{}, Services: map[string]TCPService{}}
		cfg.TLS = &TLSConfig{Options: map[string]TLSOptions{tcpOptions: {
			ALPNProtocols: []string{"postgresql", "h2", "http/1.1", "acme-tls/1"},
		}}}
	}
	if svc.WorkerID != "" {
		addWorkerTCPService(cfg.TCP, id+"-svc", replicas)
	} else {
		cfg.TCP.Services[id+"-svc"] = TCPService{LoadBalancer: TCPLoadBalancer{
			Servers: []TCPServer{{Address: net.JoinHostPort(svc.Name, strconv.Itoa(port))}},
		}}
	}
	cfg.TCP.Routers[id] = TCPRouter{
		Rule:        fmt.Sprintf("HostSNI(`%s`)", domain),
		Service:     id + "-svc",
		EntryPoints: p.entryPoints(),
		TLS:         &TLS{CertResolver: tls.CertResolver, Options: tcpOptions},
	}
	return nil
}

// allowTCP limits who may use the route, if there is one.
func allowTCP(cfg *TCPConfig, id, name string, allow []string) {
	if cfg == nil {
		return
	}
	router, ok := cfg.Routers[id]
	if !ok {
		return
	}
	if cfg.Middlewares == nil {
		cfg.Middlewares = map[string]Middleware{}
	}
	cfg.Middlewares[name] = Middleware{IPAllowList: &IPAllowList{SourceRange: allow}}
	router.Middlewares = []string{name}
	cfg.Routers[id] = router
}
