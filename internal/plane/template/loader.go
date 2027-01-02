package template

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"

	"gopkg.in/yaml.v3"

	"github.com/codifystudios/tidefly/templates"
)

// ErrNotFound means there is no template with the slug.
var ErrNotFound = errors.New("template not found")

// Loader holds the templates of this build. They are read once and not changed.
type Loader struct {
	all    []*Template
	bySlug map[string]*Template
}

// NewLoader reads the built-in templates.
func NewLoader() (*Loader, error) {
	return Load(templates.Files)
}

// Load reads every <category>/<slug>.yaml of files and the icon beside it.
func Load(files fs.FS) (*Loader, error) {
	names, err := fs.Glob(files, "*/*.yaml")
	if err != nil {
		return nil, err
	}
	l := &Loader{bySlug: make(map[string]*Template, len(names))}
	for _, name := range names {
		t, err := parse(files, name)
		if err != nil {
			return nil, fmt.Errorf("template %s: %w", name, err)
		}
		if _, ok := l.bySlug[t.Slug]; ok {
			return nil, fmt.Errorf("template %s: slug %q is used twice", name, t.Slug)
		}
		l.all = append(l.all, t)
		l.bySlug[t.Slug] = t
	}
	return l, nil
}

func parse(files fs.FS, name string) (*Template, error) {
	data, err := fs.ReadFile(files, name)
	if err != nil {
		return nil, err
	}
	var t Template
	d := yaml.NewDecoder(bytes.NewReader(data))
	d.KnownFields(true)
	if err := d.Decode(&t); err != nil {
		return nil, err
	}
	if want := path.Base(name); t.Slug+".yaml" != want {
		return nil, fmt.Errorf("slug %q does not match the file name %q", t.Slug, want)
	}
	if t.Spec == nil {
		return nil, errors.New("manifest is missing")
	}
	t.Category = path.Dir(name)
	icon, err := fs.ReadFile(files, path.Join(t.Category, t.Slug+".svg"))
	if err != nil {
		return nil, fmt.Errorf("icon: %w", err)
	}
	t.Icon = string(icon)
	t.Exposable = exposeOf(t.Spec) != nil
	t.Protocol = "http"
	if p, ok := exposeOf(t.Spec)["protocol"].(string); ok {
		t.Protocol = p
	}
	t.Manifest, err = marshal(t.Spec)
	return &t, err
}

// List returns the templates that keep accepts, ordered by category and slug.
func (l *Loader) List(keep func(Summary) bool) []Summary {
	out := []Summary{}
	for _, t := range l.all {
		if s := t.ToSummary(); keep == nil || keep(s) {
			out = append(out, s)
		}
	}
	return out
}

// ByCategory and ByTag select templates for List.
func ByCategory(category string) func(Summary) bool {
	return func(s Summary) bool { return s.Category == category }
}

func ByTag(tag string) func(Summary) bool {
	return func(s Summary) bool { return slices.Contains(s.Tags, tag) }
}

// Get returns the template with the slug.
func (l *Loader) Get(slug string) (*Template, error) {
	t, ok := l.bySlug[slug]
	if !ok {
		return nil, ErrNotFound
	}
	return t, nil
}
