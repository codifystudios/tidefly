package env

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io/fs"
	"maps"
	"os"
	"slices"
	"strings"
)

// The variables the installer reads and writes in an env file.
const (
	ProviderToken   = "TRAEFIK_PROVIDER_TOKEN"
	CrowdSecKey     = "CROWDSEC_API_KEY"
	ComposeProfiles = "COMPOSE_PROFILES"
	// Older installers wrote CROWDSEC_ENABLED for a CrowdSec on the host, which
	// Traefik cannot reach. The new name keeps the bouncer off for them.
	CrowdSecBouncer = "CROWDSEC_BOUNCER"
	ProfileCrowdSec = "crowdsec"
)

// Get returns the value of a variable, empty if the file does not have it.
func Get(path, name string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	for line := range strings.Lines(string(data)) {
		if value, ok := strings.CutPrefix(strings.TrimRight(line, "\r\n"), name+"="); ok {
			return value
		}
	}
	return ""
}

// Set writes the variables into the file and keeps every other line.
func Set(path string, vars map[string]string) error {
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	var out strings.Builder
	left := maps.Clone(vars)
	for line := range strings.Lines(string(data)) {
		line = strings.TrimRight(line, "\r\n")
		name, _, assigned := strings.Cut(line, "=")
		if value, ok := vars[name]; assigned && ok {
			line = name + "=" + value
			delete(left, name)
		}
		out.WriteString(line + "\n")
	}
	for _, name := range slices.Sorted(maps.Keys(left)) {
		out.WriteString(name + "=" + left[name] + "\n")
	}
	return os.WriteFile(path, []byte(out.String()), 0o600)
}

// EnableCrowdSec turns on the CrowdSec service of the compose file. An existing
// key stays: CrowdSec does not replace a bouncer it already knows.
func EnableCrowdSec(path string) error {
	key := Get(path, CrowdSecKey)
	if key == "" {
		var err error
		if key, err = randomHex(32); err != nil {
			return err
		}
	}
	return Set(path, map[string]string{
		CrowdSecBouncer: "true",
		CrowdSecKey:     key,
		ComposeProfiles: ProfileCrowdSec,
	})
}

// EnsureProviderToken gives Traefik and the plane the token that guards the
// routes. An installation that has one keeps it.
func EnsureProviderToken(path string) error {
	if Get(path, ProviderToken) != "" {
		return nil
	}
	token, err := randomHex(32)
	if err != nil {
		return err
	}
	return Set(path, map[string]string{ProviderToken: token})
}

func randomHex(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
