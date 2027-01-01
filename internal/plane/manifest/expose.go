package manifest

import (
	"context"
	"fmt"
	"net/netip"
	"strconv"
	"strings"

	"github.com/codifystudios/tidefly/internal/plane/models"
	"github.com/codifystudios/tidefly/internal/plane/template"
)

// ExposeChange opens a service to the outside or closes it. What an opening
// leaves out is taken from how the service was exposed before.
type ExposeChange struct {
	Enabled  bool   `json:"enabled"`
	Protocol string `json:"protocol,omitempty" enum:"http,tcp,mysql"`
	Port     int    `json:"port,omitempty" minimum:"1" maximum:"65535"`
	Domain   string `json:"domain,omitempty" maxLength:"253"`
	// Allow replaces the allowed addresses; an empty list opens to all. Left
	// out, they stay.
	Allow []string `json:"allow,omitzero" required:"false" maxItems:"50"`
}

// labelExposeAllow remembers the allowed addresses of a closed service, so that
// opening it again does not open it to all.
const labelExposeAllow = "tidefly.expose.allow"

const maxAllowed = 50

// CheckAllow returns the addresses as networks in their plain form.
func CheckAllow(list []string) ([]string, error) {
	if len(list) > maxAllowed {
		return nil, fmt.Errorf("%w: at most %d allowed addresses", ErrInvalidManifest, maxAllowed)
	}
	out := make([]string, 0, len(list))
	for _, entry := range list {
		entry = strings.TrimSpace(entry)
		if addr, err := netip.ParseAddr(entry); err == nil && addr.Zone() == "" {
			out = append(out, netip.PrefixFrom(addr, addr.BitLen()).String())
			continue
		}
		prefix, err := netip.ParsePrefix(entry)
		if err != nil {
			return nil, fmt.Errorf("%w: %q is not an IP address or network", ErrInvalidManifest, entry)
		}
		out = append(out, prefix.Masked().String())
	}
	return out, nil
}

// ClientsHidden reports whether the proxy sees another address than that of the
// client, as with a rootless runtime. A list of addresses cannot work there.
type ClientsHidden func(context.Context) bool

// refuseAllow keeps a list of addresses away from a proxy that cannot check it.
func (h *Handler) refuseAllow(ctx context.Context, allow []string) error {
	if len(allow) > 0 && h.hidden != nil && h.hidden(ctx) {
		return huma409("allowed addresses do not work with a rootless runtime: " +
			"the proxy does not see where a connection comes from")
	}
	return nil
}

// CloseExpose takes the public route away.
func (m *ServiceManifest) CloseExpose() {
	e := m.Spec.Expose
	if e == nil {
		return
	}
	if m.Metadata.Labels == nil {
		m.Metadata.Labels = map[string]string{}
	}
	if e.Port > 0 {
		m.Metadata.Labels[template.LabelExposePort] = strconv.Itoa(e.Port)
	}
	if e.Protocol != "" {
		m.Metadata.Labels[template.LabelExposeProtocol] = e.Protocol
	}
	delete(m.Metadata.Labels, labelExposeAllow)
	if len(e.Allow) > 0 {
		m.Metadata.Labels[labelExposeAllow] = strings.Join(e.Allow, ",")
	}
	m.Spec.Expose = nil
}

// OpenExpose exposes the service, or changes how it is exposed. Without any
// domain it stays reachable under none.
func (m *ServiceManifest) OpenExpose(c ExposeChange) {
	e := m.Spec.Expose
	if e == nil {
		e = &ExposeSpec{TLS: true, Protocol: m.Metadata.Labels[template.LabelExposeProtocol]}
		if resolved, err := Resolve(m); err == nil {
			e.Port = resolved.Expose.Port
		}
		if before := m.Metadata.Labels[labelExposeAllow]; before != "" {
			e.Allow = strings.Split(before, ",")
		}
		m.Spec.Expose = e
	}
	if c.Port > 0 {
		e.Port = c.Port
	}
	if c.Protocol != "" {
		e.Protocol = c.Protocol
	}
	if c.Allow != nil {
		e.Allow = c.Allow
	}
	if c.Domain != "" {
		e.Domain = strings.ToLower(c.Domain)
	}
}

// NewContainer says whether opening a service takes a new container: joining
// the proxy network does, which a database on the plane does not, and so does
// another published port of a worker. before is nil for a closed service.
func NewContainer(before *ExposeSpec, after ExposeSpec, onWorker bool) bool {
	if onWorker {
		return before == nil || before.Port != after.Port
	}
	return before == nil && after.Protocol != ProtocolMySQL
}

// closedPort is the port a closed service was exposed on, 0 if it never was.
func (m *ServiceManifest) closedPort() int {
	port, _ := strconv.Atoi(m.Metadata.Labels[template.LabelExposePort])
	return port
}

// URL is where an exposed service is reached, empty without a domain.
func (e *ExposeSpec) URL() string {
	if e == nil || e.Domain == "" {
		return ""
	}
	// The port of a database is added by whoever opens it.
	if e.Protocol == ProtocolMySQL {
		return e.Domain
	}
	if e.Protocol == ProtocolTCP {
		return e.Domain + ":443"
	}
	if e.TLS {
		return "https://" + e.Domain
	}
	return "http://" + e.Domain
}

// BaseDomain gives the domain under which services get names, or "".
type BaseDomain func(context.Context) string

// name returns the domain of a service that is exposed without one.
func (d BaseDomain) name(ctx context.Context, service string) string {
	if d == nil || service == "" {
		return ""
	}
	base := d(ctx)
	if base == "" {
		return ""
	}
	return strings.ToLower(service) + "." + base
}

// How far the opening of a database got.
const (
	// MySQLPort is where a database listens unless its manifest says otherwise.
	MySQLPort = 3306

	AccessClosed   = "closed"
	AccessClosing  = "closing"
	AccessWaiting  = "waiting_certificate"
	AccessStarting = "starting"
	AccessOpen     = "open"
	AccessDown     = "database_down"
	AccessNoTLS    = "database_without_tls"
	// The certificate of the database could not be read in its container, or
	// the database shows another one than was read.
	AccessUnverified = "database_unverified"
	AccessUntrusted  = "database_untrusted"
	// The agent of the worker is too old to look into the database.
	AccessOutdated = "agent_outdated"
	AccessFailed   = "failed"
)

// DatabaseAccess is the state of an opened database and where clients reach it.
type DatabaseAccess struct {
	State   string `json:"state" enum:"closed,closing,waiting_certificate,starting,open,database_down,database_without_tls,failed"`
	Address string `json:"address,omitempty"`
}

// Databases opens databases to the outside.
type Databases interface {
	Access(serviceID string) DatabaseAccess
	// Refusal says why the service cannot be opened, empty if it can.
	Refusal(svc *models.Service) string
}
