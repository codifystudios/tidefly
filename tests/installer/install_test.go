package installer_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// withDomain adds what every production installation needs.
func withDomain(args ...string) []string {
	return append([]string{"--domain", "example.org", "--acme-email", "ops@example.org"}, args...)
}

var production = []string{
	"--runtime", "docker", "--domain", "Apps.example.org", "--acme-email", "ops@example.org",
	"--admin-email", "admin@example.org", "--admin-first-name", "Ada", "--admin-last-name", "Byron",
}

func TestMissingFlagsChangeNothing(t *testing.T) {
	h := newHost(t)
	_, err := h.run("")
	if err == nil {
		t.Fatal("installed without knowing the domain or the administrator")
	}
	for _, want := range []string{"--domain", "--acme-email", "--admin-email"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error does not name %s: %v", want, err)
		}
	}
	if _, err := os.Stat(h.dir); !os.IsNotExist(err) {
		t.Error("something was written")
	}
}

func TestBadValuesChangeNothing(t *testing.T) {
	for name, args := range map[string][]string{
		"domain":   {"--domain", "a`b", "--acme-email", "a@example.org", "--skip-admin"},
		"email":    {"--domain", "example.org", "--acme-email", "A <a@example.org>", "--skip-admin"},
		"dev":      {"--dev", "--domain", "example.org", "--skip-admin"},
		"fail2ban": withDomain("--fail2ban", "--skip-admin"),
	} {
		t.Run(name, func(t *testing.T) {
			h := newHost(t)
			if out, err := h.run("", args...); err == nil {
				t.Fatalf("accepted:\n%s", out)
			}
			if _, err := os.Stat(h.dir); !os.IsNotExist(err) {
				t.Error("something was written")
			}
		})
	}
}

func TestInstall(t *testing.T) {
	h := newHost(t)
	t.Setenv("TIDEFLY_ADMIN_PASSWORD", `with "quotes" and \ ü`)
	out, err := h.run("", production...)
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	wantInOrder(t, h.calls(),
		"compose version", "pull ghcr.io/codifystudios/tidefly-plane", " down --remove-orphans",
		" up -d postgres traefik crowdsec", "tidefly_postgres", " up -d backend ui", "tidefly_backend")
	got := h.read(".env")
	for _, want := range []string{
		"TRAEFIK_ENABLED=true\n", "TRAEFIK_BASE_DOMAIN=apps.example.org\n",
		"TRAEFIK_ACME_EMAIL=ops@example.org\n", "TRAEFIK_ACME_STAGING=false\n",
		"INSTANCE_URL=https://dashboard.apps.example.org\n", "COMPOSE_PROFILES=crowdsec\n",
		"DOCKER_SOCK=" + h.socket + "\n",
	} {
		if strings.Count(got, want) != 1 {
			t.Errorf("%q is not there once", want)
		}
	}
	if len(h.admins) != 1 || h.admins[0]["password"] != `with "quotes" and \ ü` {
		t.Errorf("administrators = %v", h.admins)
	}
	wantInOrder(t, out, "https://dashboard.apps.example.org")

	// A second run without any flag keeps what the first one set.
	h.noSocket = true
	out, err = h.run("")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if again := h.read(".env"); again != got {
		t.Errorf("a second run changed the settings:\n%s", again)
	}
	if len(h.admins) != 1 {
		t.Error("a second run created an administrator")
	}
}

func TestInstallAsks(t *testing.T) {
	h := newHost(t)
	// Domain, email, staging is a flag only, CrowdSec, administrator.
	answers := "example.org\nops@example.org\nn\nadmin@example.org\nAda\nByron\n"
	out, err := h.run(answers)
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if got := h.read(".env"); !strings.Contains(got, "CROWDSEC_BOUNCER=false\n") ||
		!strings.Contains(got, "TRAEFIK_BASE_DOMAIN=example.org\n") {
		t.Errorf("the answers did not arrive:\n%s", got)
	}
	if len(h.admins) != 1 || h.admins[0]["password"] != "a long password" {
		t.Errorf("administrators = %v", h.admins)
	}
}

func TestFailedFirstRunStartsOver(t *testing.T) {
	h := newHost(t)
	t.Setenv("FAKE_FAIL", "up -d backend")
	if _, err := h.run("", withDomain("--skip-admin")...); err == nil || !strings.Contains(err.Error(), "it broke") {
		t.Fatalf("err = %v", err)
	}
	wantInOrder(t, h.calls(), "up -d backend", "down --remove-orphans --volumes")

	// The next run asks for the administrator again: the database is empty.
	t.Setenv("FAKE_FAIL", "nothing fails")
	out, err := h.run("example.org\nops@example.org\ny\nadmin@example.org\nAda\nByron\n", "--runtime", "docker")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if len(h.admins) != 1 {
		t.Errorf("administrators = %v\n%s", h.admins, out)
	}
}

func TestFailedSecondRunKeepsData(t *testing.T) {
	h := newHost(t)
	if _, err := h.run("", withDomain("--skip-admin")...); err != nil {
		t.Fatal(err)
	}
	h.calls()
	t.Setenv("FAKE_FAIL", "up -d backend")
	if _, err := h.run(""); err == nil {
		t.Fatal("no error")
	}
	if calls := h.calls(); strings.Contains(calls, "--volumes") {
		t.Errorf("a failed re-run would delete the database:\n%s", calls)
	}
	h.read(".env")
}

func TestDevelopmentKeepsSettings(t *testing.T) {
	h := newHost(t)
	if _, err := h.run("", "--dev", "--skip-admin"); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(h.dir, ".env.dev")
	changed := strings.Replace(h.read(".env.dev"), "TRAEFIK_ENABLED=false", "TRAEFIK_ENABLED=true", 1)
	if err := os.WriteFile(file, []byte(changed), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := h.run("", "--dev", "--skip-admin"); err != nil {
		t.Fatal(err)
	}
	if got := h.read(".env.dev"); got != changed {
		t.Errorf("a second run changed the settings:\n%s", got)
	}
}

func TestDevelopment(t *testing.T) {
	h := newHost(t)
	out, err := h.run("", "--dev", "--skip-admin")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	calls := h.calls()
	wantInOrder(t, calls, "up -d postgres traefik", "tidefly_postgres_dev")
	if strings.Contains(calls, "pull ") || strings.Contains(calls, "up -d backend") {
		t.Errorf("development started the released images:\n%s", calls)
	}
	if got := h.read(".env.dev"); !strings.Contains(got, "@localhost:5432") ||
		!strings.Contains(got, "TRAEFIK_ENABLED=false\n") {
		t.Errorf("env = %s", got)
	}
	wantInOrder(t, out, "moon run web:dev")
}

func TestUninstall(t *testing.T) {
	h := newHost(t)
	if _, err := h.run("", withDomain("--skip-admin")...); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(h.dir, "notes.txt")
	if err := os.WriteFile(other, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	h.calls()

	if _, err := h.run("", "uninstall"); err == nil {
		t.Fatal("removed without confirmation")
	}
	if _, err := h.run("no\n", "uninstall"); err == nil {
		t.Fatal("removed although the answer was no")
	}
	if calls := h.calls(); calls != "" {
		t.Fatalf("something was touched:\n%s", calls)
	}

	// Settings must stay while the database might.
	t.Setenv("FAKE_FAIL", " down ")
	if _, err := h.run("yes\n", "uninstall"); err == nil {
		t.Fatal("went on although the services did not stop")
	}
	h.read(".env")
	h.calls()

	t.Setenv("FAKE_FAIL", "nothing fails")
	out, err := h.run("yes\n", "uninstall")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	calls := h.calls()
	wantInOrder(t, calls, "--profile crowdsec down --remove-orphans --volumes", "rm -f c1",
		"network rm tidefly_internal", "rmi ghcr.io/codifystudios/tidefly-plane")
	if strings.Contains(calls, "network rm other") {
		t.Error("removed a network of somebody else")
	}
	if _, err := os.Stat(filepath.Join(h.dir, ".env")); !os.IsNotExist(err) {
		t.Error("the settings are still there")
	}
	if _, err := os.Stat(other); err != nil {
		t.Error("removed a file it did not write")
	}
}
