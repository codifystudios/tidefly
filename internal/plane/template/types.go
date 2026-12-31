package template

import "encoding/json"

// Template is the full parsed template including manifest and fields.
type Template struct {
	Slug           string          `json:"slug" yaml:"slug"`
	Name           string          `json:"name" yaml:"name"`
	Category       string          `json:"category" yaml:"-"`
	Icon           string          `json:"icon" yaml:"icon"`
	Description    string          `json:"description" yaml:"description"`
	Tags           []string        `json:"tags,omitempty" yaml:"tags,omitempty"`
	Versions       []string        `json:"versions" yaml:"versions"`
	DefaultVersion string          `json:"default_version" yaml:"default_version"`
	DocsURL        string          `json:"docs_url,omitempty" yaml:"docs_url,omitempty"`
	MinTidefly     string          `json:"min_tidefly,omitempty" yaml:"min_tidefly,omitempty"`
	Official       bool            `json:"official" yaml:"official"`
	Fields         []TemplateField `json:"fields" yaml:"fields"`

	// Manifest is Spec as JSON, with its {placeholders}.
	Manifest json.RawMessage `json:"manifest,omitempty" yaml:"-"`
	// Exposable says that the service can get a public HTTPS route: the
	// manifest has spec.expose.
	Exposable bool `json:"exposable" yaml:"-"`
	// Protocol is how an exposed service is reached: http by a public URL, tcp
	// by TLS on port 443, mysql on a port of its own.
	Protocol string         `json:"protocol" yaml:"-" enum:"http,tcp,mysql"`
	Spec     map[string]any `json:"-" yaml:"manifest"`
}

type TemplateField struct {
	Key               string           `json:"key" yaml:"key"`
	Label             string           `json:"label" yaml:"label"`
	Type              string           `json:"type" yaml:"type" enum:"string,port,credential,boolean,select"`
	Default           any              `json:"default,omitempty" yaml:"default,omitempty"`
	Placeholder       string           `json:"placeholder,omitempty" yaml:"placeholder,omitempty"`
	Required          bool             `json:"required" yaml:"required"`
	Generated         bool             `json:"generated" yaml:"generated"`
	StoreHash         bool             `json:"store_hash,omitempty" yaml:"store_hash,omitempty"`
	ShowPlaintextOnce bool             `json:"show_plaintext_once,omitempty" yaml:"show_plaintext_once,omitempty"`
	DependsOn         string           `json:"depends_on,omitempty" yaml:"depends_on,omitempty"`
	Hint              string           `json:"hint,omitempty" yaml:"hint,omitempty"`
	Options           []TemplateOption `json:"options,omitempty" yaml:"options,omitempty"`
}

type TemplateOption struct {
	Value string `json:"value" yaml:"value"`
	Label string `json:"label" yaml:"label"`
}
