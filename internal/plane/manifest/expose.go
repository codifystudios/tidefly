package manifest

import (
	"context"
	"strconv"
	"strings"

	"github.com/codifystudios/tidefly/internal/plane/template"
)

// ExposeChange opens a service to the outside or closes it. What an opening
// leaves out is taken from how the service was exposed before.
type ExposeChange struct {
	Enabled  bool   `json:"enabled"`
	Protocol string `json:"protocol,omitempty" enum:"http,tcp"`
	Port     int    `json:"port,omitempty" minimum:"1" maximum:"65535"`
	Domain   string `json:"domain,omitempty" maxLength:"253"`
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
		m.Spec.Expose = e
	}
	if c.Port > 0 {
		e.Port = c.Port
	}
	if c.Protocol != "" {
		e.Protocol = c.Protocol
	}
	if c.Domain != "" {
		e.Domain = strings.ToLower(c.Domain)
	}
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
