package template

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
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

// ErrExpose means that the template cannot be exposed as asked.
var ErrExpose = errors.New("expose")

// Resolve fills the placeholders of the manifest with vars and the version, and
// generates the credentials that vars does not give. Without expose the service
// gets no public route; with it vars or the template have to give the domain.
func (t *Template) Resolve(vars map[string]string, version string, expose bool) (*ResolveResult, error) {
	if expose && !t.Exposable {
		return nil, fmt.Errorf("%w: %s cannot be exposed yet", ErrExpose, t.Name)
	}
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
	// fill copies, so the template itself stays as it is.
	spec := fill(t.Spec, strings.NewReplacer(pairs...)).(map[string]any)
	if !expose {
		closeExpose(spec)
	} else if domain, _ := exposeOf(spec)["domain"].(string); domain == "" || strings.Contains(domain, "{") {
		return nil, fmt.Errorf("%w: a domain is required", ErrExpose)
	}
	data, err := marshal(spec)
	if err != nil {
		return nil, err
	}
	return &ResolveResult{ManifestJSON: string(data), Credentials: credentials}, nil
}

// A closed service keeps in these labels how it is exposed, so that opening it
// again does not guess.
const (
	LabelExposePort     = "tidefly.expose.port"
	LabelExposeProtocol = "tidefly.expose.protocol"
)

// closeExpose removes spec.expose and keeps in the labels what the service
// needs to be opened later.
func closeExpose(spec map[string]any) {
	expose := exposeOf(spec)
	if expose == nil {
		return
	}
	metadata, _ := spec["metadata"].(map[string]any)
	labels, _ := metadata["labels"].(map[string]any)
	if labels == nil {
		labels = map[string]any{}
		metadata["labels"] = labels
	}
	for label, key := range map[string]string{LabelExposePort: "port", LabelExposeProtocol: "protocol"} {
		if v, ok := expose[key]; ok {
			labels[label] = fmt.Sprint(v)
		}
	}
	delete(spec["spec"].(map[string]any), "expose")
}

// exposeOf returns spec.expose of a manifest, or nil.
func exposeOf(manifest map[string]any) map[string]any {
	spec, _ := manifest["spec"].(map[string]any)
	expose, _ := spec["expose"].(map[string]any)
	return expose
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
