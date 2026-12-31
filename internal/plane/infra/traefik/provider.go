package traefik

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strings"

	"github.com/codifystudios/tidefly/internal/plane/manifest"
	"github.com/codifystudios/tidefly/internal/plane/models"
	"github.com/codifystudios/tidefly/internal/plane/platform/ca"
	"github.com/codifystudios/tidefly/internal/plane/platform/config"
	"gorm.io/gorm"
)

// Provider generates Traefik HTTP Provider configuration from the database.
// Traefik polls GET /api/v1/internal/traefik-config every 5s.
type Provider struct {
	db  *gorm.DB
	cfg config.TraefikConfig
	dev bool
	// link is nil where workers cannot be reached.
	link func() (ca.Link, error)
	// hidden is set where the proxy does not see the address of a client.
	hidden func(context.Context) bool
}

func NewProvider(db *gorm.DB, cfg config.TraefikConfig, dev bool) *Provider {
	return &Provider{db: db, cfg: cfg, dev: dev}
}

// ReachWorkers makes the provider route to services on workers. The routes
// carry the key Traefik shows them, so they need a provider token.
func (p *Provider) ReachWorkers(link func() (ca.Link, error)) { p.link = link }

// HideClients makes the provider leave out routes with allowed addresses where
// they cannot be checked: better closed than open to the wrong ones.
func (p *Provider) HideClients(hidden func(context.Context) bool) { p.hidden = hidden }

// TraefikConfig is the full dynamic configuration returned to Traefik.
type TraefikConfig struct {
	HTTP HTTPConfig `json:"http"`
	// TCP is left out when empty: Traefik refuses a config with empty maps.
	TCP *TCPConfig `json:"tcp,omitempty"`
	TLS *TLSConfig `json:"tls,omitempty"`
}

type HTTPConfig struct {
	Routers     map[string]Router     `json:"routers"`
	Services    map[string]Service    `json:"services"`
	Middlewares map[string]Middleware `json:"middlewares"`

	ServersTransports map[string]ServersTransport `json:"serversTransports,omitempty"`
}

type Router struct {
	Rule        string   `json:"rule"`
	Service     string   `json:"service"`
	EntryPoints []string `json:"entryPoints"`
	Middlewares []string `json:"middlewares,omitempty"`
	Priority    int      `json:"priority,omitempty"`
	TLS         *TLS     `json:"tls,omitempty"`
}

type TLS struct {
	CertResolver string `json:"certResolver,omitempty"`
	Options      string `json:"options,omitempty"`
}

type Service struct {
	LoadBalancer LoadBalancer `json:"loadBalancer,omitzero"`
	Weighted     *Weighted    `json:"weighted,omitempty"`
}

type LoadBalancer struct {
	Servers          []Server `json:"servers"`
	ServersTransport string   `json:"serversTransport,omitempty"`
}

type Server struct {
	URL string `json:"url"`
}

type Middleware struct {
	ForwardAuth    *ForwardAuth    `json:"forwardAuth,omitempty"`
	RedirectScheme *RedirectScheme `json:"redirectScheme,omitempty"`
	RateLimit      *RateLimit      `json:"rateLimit,omitempty"`
	Headers        *Headers        `json:"headers,omitempty"`
	Plugin         map[string]any  `json:"plugin,omitempty"`
	IPAllowList    *IPAllowList    `json:"ipAllowList,omitempty"`
}

type IPAllowList struct {
	SourceRange []string `json:"sourceRange"`
}

type ForwardAuth struct {
	Address string `json:"address"`
}

type RedirectScheme struct {
	Scheme    string `json:"scheme"`
	Permanent bool   `json:"permanent"`
}

// RateLimit is a Traefik-native rate limit (per client IP, in-memory). It sits
// in front of the backend as volumetric flood protection — the app keeps its
// own finer-grained limits (RateLimitAPI / RateLimitSignIn).
type RateLimit struct {
	Average int    `json:"average"`
	Burst   int    `json:"burst"`
	Period  string `json:"period,omitempty"`
}

// Headers sets baseline security response headers.
type Headers struct {
	STSSeconds           int64  `json:"stsSeconds,omitempty"`
	STSIncludeSubdomains bool   `json:"stsIncludeSubdomains,omitempty"`
	STSPreload           bool   `json:"stsPreload,omitempty"`
	ContentTypeNosniff   bool   `json:"contentTypeNosniff,omitempty"`
	BrowserXSSFilter     bool   `json:"browserXssFilter,omitempty"`
	ReferrerPolicy       string `json:"referrerPolicy,omitempty"`
	FrameOptionsValue    string `json:"customFrameOptionsValue,omitempty"`
}

// serviceExpose extracts expose config from ManifestJSON.
type serviceExpose struct {
	Domain   string
	Port     int
	Protocol string
	Allow    []string
}

func extractExpose(manifestJSON string) *serviceExpose {
	if manifestJSON == "" {
		return nil
	}
	var m struct {
		Spec struct {
			Expose struct {
				Domain string `json:"domain"`
				Port   int    `json:"port"`
				TLS    bool   `json:"tls"`

				Protocol string   `json:"protocol"`
				Allow    []string `json:"allow"`
			} `json:"expose"`
		} `json:"spec"`
	}
	if err := json.Unmarshal([]byte(manifestJSON), &m); err != nil {
		return nil
	}
	if m.Spec.Expose.Domain == "" {
		return nil
	}
	return &serviceExpose{
		Domain:   m.Spec.Expose.Domain,
		Port:     m.Spec.Expose.Port,
		Protocol: m.Spec.Expose.Protocol,
		Allow:    m.Spec.Expose.Allow,
	}
}

// Generate builds the full Traefik dynamic config from the DB.
func (p *Provider) Generate(ctx context.Context) (*TraefikConfig, error) {
	cfg := &TraefikConfig{
		HTTP: HTTPConfig{
			Routers:     make(map[string]Router),
			Services:    make(map[string]Service),
			Middlewares: make(map[string]Middleware),
		},
	}

	p.addSharedMiddlewares(cfg)
	p.addCrowdSec(cfg)

	// Dashboard routes (Tidefly UI + API + optional Traefik dashboard).
	// The Traefik dashboard is toggled live from the DB (SystemSettings), so
	// admins can switch it on/off from the UI — the next poll (<=5s) picks it up
	// without a restart. No route is generated while it's off.
	if p.cfg.Enabled && p.cfg.BaseDomain != "" {
		p.addDashboardRoutes(cfg)
		if p.dashboardEnabled(ctx) {
			p.addTraefikDashboardRoute(cfg)
		}
	}

	// Service routes from DB — parse expose config from ManifestJSON.
	// A public URL marks a service that was deployed once. It keeps its route
	// while it is rebuilt or after that failed, unless it was stopped.
	var services []models.Service
	if err := p.db.WithContext(ctx).
		Where("manifest_service = ? AND manifest_json != ''", true).
		Where("status = ? OR (status <> ? AND public_url <> '')",
			models.ServiceStatusRunning, models.ServiceStatusStopped).
		Order("created_at").
		Find(&services).Error; err != nil {
		return nil, fmt.Errorf("traefik provider: list services: %w", err)
	}

	routes, err := p.byDomain(ctx, services)
	if err != nil {
		return nil, err
	}
	for domain, svc := range routes {
		expose := extractExpose(svc.ManifestJSON)
		// Its own prefix and the ID keep a service from naming the route of
		// Tidefly or of another service.
		routerID := "app-" + sanitize(svc.Name) + "-" + svc.ID.String()
		serviceID := routerID + "-svc"
		if expose.Protocol == manifest.ProtocolMySQL {
			// The gateway serves the database. This route only makes Traefik get
			// the certificate and leads nowhere.
			if tls := p.tls(); tls != nil && svc.WorkerID == "" {
				cfg.HTTP.Routers[routerID] = Router{
					Rule:        fmt.Sprintf("Host(`%s`)", domain),
					Service:     "noop@internal",
					EntryPoints: p.entryPoints(),
					TLS:         tls,
				}
			}
			continue
		}

		var allow string
		if len(expose.Allow) > 0 {
			if p.hidden != nil && p.hidden(ctx) {
				continue
			}
			allow = routerID + "-allow"
		}

		if expose.Protocol == manifest.ProtocolTCP {
			if err := p.addTCPRoute(ctx, cfg, routerID, domain, svc, expose.Port); err != nil {
				return nil, err
			}
			if allow != "" {
				allowTCP(cfg.TCP, routerID, allow, expose.Allow)
			}
			continue
		}

		if svc.WorkerID != "" {
			ok, err := p.addWorkerService(ctx, cfg, serviceID, svc)
			if err != nil {
				return nil, err
			}
			if !ok {
				continue
			}
		} else {
			upstream := fmt.Sprintf("http://%s:%d", svc.Name, expose.Port)
			if expose.Port == 0 {
				upstream = fmt.Sprintf("http://%s", svc.Name)
			}
			cfg.HTTP.Services[serviceID] = Service{LoadBalancer: LoadBalancer{Servers: []Server{{URL: upstream}}}}
		}

		middlewares := p.baseMiddlewares()
		if allow != "" {
			cfg.HTTP.Middlewares[allow] = Middleware{IPAllowList: &IPAllowList{SourceRange: expose.Allow}}
			// First, so that nothing else answers a stranger.
			middlewares = append([]string{allow}, middlewares...)
		}
		cfg.HTTP.Routers[routerID] = Router{
			Rule:        fmt.Sprintf("Host(`%s`)", domain),
			Service:     serviceID,
			EntryPoints: p.entryPoints(),
			Middlewares: middlewares,
			TLS:         p.tls(),
		}
	}

	return cfg, nil
}

// addSharedMiddlewares defines the reusable middlewares referenced by routers.
func (p *Provider) addSharedMiddlewares(cfg *TraefikConfig) {
	// ForwardAuth — protects the Traefik dashboard with Tidefly's session auth.
	cfg.HTTP.Middlewares["tidefly-auth"] = Middleware{
		ForwardAuth: &ForwardAuth{
			Address: "http://tidefly_backend:8181/api/v1/auth/traefik",
		},
	}

	// General rate limit — generous, absorbs volumetric floods before the
	// backend. Normal browsing / WS upgrades stay well under this.
	cfg.HTTP.Middlewares["tidefly-ratelimit"] = Middleware{
		RateLimit: &RateLimit{Average: 100, Burst: 200, Period: "1s"},
	}

	// Strict rate limit — only for the auth endpoints (login/register/refresh),
	// to slow credential stuffing / brute force at the edge.
	cfg.HTTP.Middlewares["tidefly-ratelimit-auth"] = Middleware{
		RateLimit: &RateLimit{Average: 10, Burst: 20, Period: "1s"},
	}

	// Security headers — HSTS only makes sense on TLS, so skip it in dev.
	h := &Headers{
		ContentTypeNosniff: true,
		BrowserXSSFilter:   true,
		ReferrerPolicy:     "strict-origin-when-cross-origin",
		FrameOptionsValue:  "SAMEORIGIN",
	}
	if !p.dev {
		h.STSSeconds = 31536000
		h.STSIncludeSubdomains = true
		h.STSPreload = true
	}
	cfg.HTTP.Middlewares["tidefly-headers"] = Middleware{Headers: h}
}

// baseMiddlewares is the default chain for exposed services: flood protection
// + security headers.
func (p *Provider) baseMiddlewares() []string {
	return p.chain("tidefly-ratelimit", "tidefly-headers")
}

func (p *Provider) addDashboardRoutes(cfg *TraefikConfig) {
	host := "dashboard." + p.cfg.BaseDomain
	certResolver := "letsencrypt"
	if p.cfg.ACMEStaging {
		certResolver = "letsencrypt-staging"
	}

	// Auth endpoints -> backend, with the STRICT rate limit. Higher priority so
	// it wins over the general /api router below.
	cfg.HTTP.Routers["tidefly-auth-api"] = Router{
		Rule:        fmt.Sprintf("Host(`%s`) && PathPrefix(`/api/v1/auth`)", host),
		Service:     "tidefly-backend-svc",
		EntryPoints: p.entryPoints(),
		Middlewares: p.chain("tidefly-ratelimit-auth", "tidefly-headers"),
		Priority:    100,
		TLS:         p.tlsWith(certResolver),
	}

	// API + WS + docs -> backend
	cfg.HTTP.Routers["tidefly-api"] = Router{
		Rule:        fmt.Sprintf("Host(`%s`) && (PathPrefix(`/api`) || PathPrefix(`/docs`) || PathPrefix(`/openapi`))", host),
		Service:     "tidefly-backend-svc",
		EntryPoints: p.entryPoints(),
		Middlewares: p.baseMiddlewares(),
		TLS:         p.tlsWith(certResolver),
	}

	// UI -> frontend
	cfg.HTTP.Routers["tidefly-ui"] = Router{
		Rule:        fmt.Sprintf("Host(`%s`)", host),
		Service:     "tidefly-ui-svc",
		EntryPoints: p.entryPoints(),
		Middlewares: p.baseMiddlewares(),
		TLS:         p.tlsWith(certResolver),
	}

	cfg.HTTP.Services["tidefly-backend-svc"] = Service{
		LoadBalancer: LoadBalancer{
			Servers: []Server{{URL: "http://tidefly_backend:8181"}},
		},
	}

	cfg.HTTP.Services["tidefly-ui-svc"] = Service{
		LoadBalancer: LoadBalancer{
			Servers: []Server{{URL: "http://tidefly_ui:3000"}},
		},
	}
}

// dashboardEnabled reads the live toggle from SystemSettings. On any error it
// returns false — off is the safe default (dashboard stays unexposed).
func (p *Provider) dashboardEnabled(ctx context.Context) bool {
	var s models.SystemSettings
	if err := p.db.WithContext(ctx).First(&s).Error; err != nil {
		return false
	}
	return s.TraefikDashboardEnabled
}

// addTraefikDashboardRoute exposes Traefik's built-in dashboard at
// dashboard.<BaseDomain>/traefik, on the one host that gets the session cookie,
// gated behind the tidefly-auth ForwardAuth middleware.
// api@internal is a Traefik-internal service (needs --api.dashboard=true) and
// must NOT be declared in HTTP.Services.
func (p *Provider) addTraefikDashboardRoute(cfg *TraefikConfig) {
	host := "dashboard." + p.cfg.BaseDomain
	certResolver := "letsencrypt"
	if p.cfg.ACMEStaging {
		certResolver = "letsencrypt-staging"
	}

	cfg.HTTP.Routers["traefik-dashboard"] = Router{
		// Needs --api.basepath=/traefik on Traefik.
		Rule:        fmt.Sprintf("Host(`%s`) && PathPrefix(`/traefik`)", host),
		Priority:    100,
		Service:     "api@internal",
		EntryPoints: p.entryPoints(),
		Middlewares: p.chain("tidefly-ratelimit", "tidefly-headers", "tidefly-auth"),
		TLS:         p.tlsWith(certResolver),
	}
}

func (p *Provider) entryPoints() []string {
	if p.dev {
		return []string{"web"}
	}
	return []string{"websecure"}
}

func (p *Provider) tls() *TLS {
	return p.tlsWith("letsencrypt")
}

func (p *Provider) tlsWith(certResolver string) *TLS {
	if p.dev {
		return nil
	}
	if p.cfg.ACMEStaging {
		certResolver = "letsencrypt-staging"
	}
	return &TLS{CertResolver: certResolver}
}

// TokenHeader carries the provider token.
const TokenHeader = "X-Tidefly-Token"

// Handler returns an HTTP handler for the Traefik HTTP Provider endpoint. With a
// provider token set, a request without it is not found.
func (p *Provider) Handler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token := p.cfg.ProviderToken
		if token != "" && subtle.ConstantTimeCompare([]byte(r.Header.Get(TokenHeader)), []byte(token)) != 1 {
			http.NotFound(w, r)
			return
		}
		cfg, err := p.Generate(r.Context())
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(cfg)
	}
}

var nonAlphanumDash = regexp.MustCompile(`[^a-z0-9-]+`)

func sanitize(s string) string {
	s = strings.ToLower(s)
	s = nonAlphanumDash.ReplaceAllString(s, "-")
	return strings.Trim(s, "-")
}
