package template

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"strings"
)

// ResolveResult holds the resolved manifest and any generated credentials.
type ResolveResult struct {
	// ManifestJSON is the service manifest ready to deploy.
	ManifestJSON string

	// Credentials holds generated plaintext values of fields with
	// show_plaintext_once, by field key.
	Credentials map[string]string
}

// Resolve fills the placeholders of the manifest with vars and the version, and
// generates the credentials that vars does not give.
func (t *Template) Resolve(vars map[string]string, version string) (*ResolveResult, error) {
	credentials := make(map[string]string)
	all := make(map[string]string, len(vars)+1)
	maps.Copy(all, vars)

	for _, f := range t.Fields {
		if f.Type != "credential" || all[f.Key] != "" || !f.Generated {
			continue
		}
		cred, err := generateCredential()
		if err != nil {
			return nil, fmt.Errorf("generate credential for %q: %w", f.Key, err)
		}
		all[f.Key] = cred
		if f.ShowPlaintextOnce {
			credentials[f.Key] = cred
		}
	}
	if version == "" {
		version = t.DefaultVersion
	}
	all["version"] = version

	pairs := make([]string, 0, 2*len(all))
	for k, v := range all {
		pairs = append(pairs, "{"+k+"}", v)
	}
	// The values are filled into the parsed manifest, so that none of them can
	// add to its structure.
	manifest, err := marshal(fill(t.Spec, strings.NewReplacer(pairs...)))
	if err != nil {
		return nil, err
	}
	return &ResolveResult{ManifestJSON: string(manifest), Credentials: credentials}, nil
}

// fill returns a copy of v with the placeholders of its strings replaced.
func fill(v any, r *strings.Replacer) any {
	switch v := v.(type) {
	case string:
		return r.Replace(v)
	case map[string]any:
		out := make(map[string]any, len(v))
		for k, item := range v {
			out[k] = fill(item, r)
		}
		return out
	case []any:
		out := make([]any, len(v))
		for i, item := range v {
			out[i] = fill(item, r)
		}
		return out
	}
	return v
}

func marshal(v any) (json.RawMessage, error) {
	data, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("manifest: %w", err)
	}
	return data, nil
}

// generateCredential creates a random credential of 48 hex digits.
func generateCredential() (string, error) {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
