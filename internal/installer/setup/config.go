package setup

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/codifystudios/tidefly/internal/installer/env"
	"github.com/codifystudios/tidefly/internal/plane/hosts"
)

const (
	docker      = "docker"
	podman      = "podman"
	passwordEnv = "TIDEFLY_ADMIN_PASSWORD"
)

// config is one installation, checked before anything changes.
type config struct {
	runtime, socket    string
	dev                bool
	domain, acmeEmail  string
	staging            bool
	crowdSec, fail2ban bool
	needsRuntime       bool
	// existing is set when an installation was there before this run.
	existing bool
	admin    *account
}

func (c config) composeFile() string {
	if c.dev {
		return filepath.Join(env.PlaneDir(), "docker-compose.dev.yaml")
	}
	return filepath.Join(env.PlaneDir(), "docker-compose.yaml")
}

func (c config) envFile() string {
	if c.dev {
		return filepath.Join(env.PlaneDir(), ".env.dev")
	}
	return filepath.Join(env.PlaneDir(), ".env")
}

type resolver struct {
	p       *prompter
	opts    Options
	f       flags
	changed func(string) bool
	// missing names what a run without a terminal would have to ask for.
	missing []string
	cfg     config
}

func resolve(ctx context.Context, p *prompter, opts Options, f flags, changed func(string) bool) (config, error) {
	r := &resolver{p: p, opts: opts, f: f, changed: changed, cfg: config{dev: f.dev}}
	if f.dev {
		for _, name := range []string{"domain", "acme-email", "acme-staging", "crowdsec", "fail2ban"} {
			if changed(name) {
				return r.cfg, fmt.Errorf("--%s does not go with --dev", name)
			}
		}
	}
	if err := r.chooseRuntime(ctx); err != nil {
		return r.cfg, err
	}
	// Before anything is written, so that a first run cannot look like a second.
	r.cfg.existing = hasData(ctx, r.cfg)

	steps := []func() error{r.proxy, r.hardening, r.admin}
	if f.dev {
		steps = []func() error{r.admin}
	}
	for _, step := range steps {
		if err := step(); err != nil {
			return r.cfg, err
		}
	}
	if len(r.missing) > 0 {
		return r.cfg, fmt.Errorf("without a terminal these are needed:\n  %s", strings.Join(r.missing, "\n  "))
	}
	return r.cfg, nil
}

// value returns the flag, or else asks for it in a terminal.
func (r *resolver) value(flag, given, question, def string) (string, error) {
	switch {
	case given != "":
		return given, nil
	case r.p.yes && def != "":
		return def, nil
	case r.p.terminal:
		return r.p.ask(question, def)
	case def != "":
		return def, nil
	}
	r.missing = append(r.missing, "--"+flag)
	return "", nil
}

// proxy settles the domain. Only Traefik publishes the dashboard, so there is
// no installation without one. A second run keeps what the first one set.
func (r *resolver) proxy() error {
	file := r.cfg.envFile()
	var domain, email string
	// The template of a new file holds examples, not choices.
	if env.Get(file, "TRAEFIK_ENABLED") == "true" {
		domain = env.Get(file, "TRAEFIK_BASE_DOMAIN")
		email = env.Get(file, "TRAEFIK_ACME_EMAIL")
	}
	if r.f.domain != "" {
		domain = r.f.domain
	}
	domain, err := r.value("domain", domain, "Domain of this server, the dashboard gets dashboard.<domain>", "")
	if err != nil {
		return err
	}
	if domain != "" && !hosts.Valid(domain) {
		return fmt.Errorf("%q is not a domain name", domain)
	}
	if r.f.acmeEmail != "" {
		email = r.f.acmeEmail
	}
	if email, err = r.value("acme-email", email, "Email address for Let's Encrypt", ""); err != nil {
		return err
	}
	if domain == "" || email == "" {
		if r.p.terminal {
			return errors.New("domain and email address are required")
		}
		return nil
	}
	if err := validEmail(email); err != nil {
		return err
	}
	r.cfg.domain, r.cfg.acmeEmail = strings.ToLower(domain), email
	r.cfg.staging = env.Get(file, "TRAEFIK_ACME_STAGING") == "true"
	if r.changed("acme-staging") {
		r.cfg.staging = r.f.staging
	}
	return nil
}

func (r *resolver) hardening() error {
	file := r.cfg.envFile()
	before := env.Get(file, env.CrowdSecBouncer)
	root := r.opts.Root
	if r.f.fail2ban && !root {
		return errors.New("--fail2ban needs root")
	}
	ask := r.p.terminal && !r.p.yes
	if ask {
		r.p.printf("\nYou are responsible for your own security configuration. " +
			"These are sensible defaults, review them for your server.\n")
	}

	var err error
	switch {
	case r.changed("crowdsec"):
		r.cfg.crowdSec = r.f.crowdSec
	case r.cfg.existing && before != "":
		r.cfg.crowdSec = before == "true"
	case ask:
		r.cfg.crowdSec, err = r.p.confirm("Block attackers with CrowdSec?", true)
	default:
		r.cfg.crowdSec = true
	}
	if err != nil {
		return err
	}

	switch {
	case r.changed("fail2ban"):
		r.cfg.fail2ban = r.f.fail2ban
	case !root:
		if ask {
			r.p.printf("Fail2ban is left out, it needs root.\n")
		}
	case r.p.terminal:
		r.cfg.fail2ban, err = r.p.confirm("Install Fail2ban to protect SSH?", true)
	}
	return err
}

func (r *resolver) admin() error {
	given := r.f.email != "" || r.f.firstName != "" || r.f.lastName != ""
	switch {
	case r.f.skipAdmin:
		return nil
	case r.cfg.existing && !given:
		r.p.printf("Keeping the accounts of the existing installation.\n")
		return nil
	case !r.p.terminal && !given && os.Getenv(passwordEnv) == "":
		r.missing = append(r.missing, "--admin-email, --admin-first-name, --admin-last-name and "+
			passwordEnv+", or --skip-admin")
		return nil
	}

	var a account
	var err error
	if a.Email, err = r.value("admin-email", r.f.email, "Email address of the administrator", ""); err != nil {
		return err
	}
	if a.FirstName, err = r.value("admin-first-name", r.f.firstName, "First name", ""); err != nil {
		return err
	}
	if a.LastName, err = r.value("admin-last-name", r.f.lastName, "Last name", ""); err != nil {
		return err
	}
	switch a.Password = os.Getenv(passwordEnv); {
	case a.Password != "":
	case r.p.terminal:
		if a.Password, err = r.p.password("Password (at least 8 characters)"); err != nil {
			return err
		}
	default:
		r.missing = append(r.missing, passwordEnv)
	}
	if len(r.missing) > 0 {
		return nil
	}
	if a.FirstName == "" || a.LastName == "" {
		return errors.New("first and last name are required")
	}
	if utf8.RuneCountInString(a.Password) < 8 {
		return errors.New("the password needs at least 8 characters")
	}
	if err := validEmail(a.Email); err != nil {
		return err
	}
	r.cfg.admin = &a
	return nil
}

func validEmail(s string) error {
	if a, err := mail.ParseAddress(s); err != nil || a.Address != s {
		return fmt.Errorf("%q is not an email address", s)
	}
	return nil
}
