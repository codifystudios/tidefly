package traefik

import (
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
}

type TCPRouter struct {
	Rule        string   `json:"rule"`
	Service     string   `json:"service"`
	EntryPoints []string `json:"entryPoints"`
	TLS         *TLS     `json:"tls"`
}

type TCPService struct {
	LoadBalancer TCPLoadBalancer `json:"loadBalancer"`
}

type TCPLoadBalancer struct {
	Servers []TCPServer `json:"servers"`
}

type TCPServer struct {
	Address string `json:"address"`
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
// certificate there is no route: not in development, which has no TLS, and not
// to a worker, the way to which is not encrypted.
func (p *Provider) addTCPRoute(cfg *TraefikConfig, id, domain string, svc models.Service, port int) {
	tls := p.tls()
	if tls == nil || svc.WorkerID != "" || port == 0 {
		return
	}
	if cfg.TCP == nil {
		cfg.TCP = &TCPConfig{Routers: map[string]TCPRouter{}, Services: map[string]TCPService{}}
		cfg.TLS = &TLSConfig{Options: map[string]TLSOptions{tcpOptions: {
			ALPNProtocols: []string{"postgresql", "h2", "http/1.1", "acme-tls/1"},
		}}}
	}
	cfg.TCP.Routers[id] = TCPRouter{
		Rule:        fmt.Sprintf("HostSNI(`%s`)", domain),
		Service:     id + "-svc",
		EntryPoints: p.entryPoints(),
		TLS:         &TLS{CertResolver: tls.CertResolver, Options: tcpOptions},
	}
	cfg.TCP.Services[id+"-svc"] = TCPService{LoadBalancer: TCPLoadBalancer{
		Servers: []TCPServer{{Address: net.JoinHostPort(svc.Name, strconv.Itoa(port))}},
	}}
}
