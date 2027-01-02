package template_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/codifystudios/tidefly/internal/plane/manifest"
	"github.com/codifystudios/tidefly/internal/plane/template"
)

// values fills every field a user types in.
func values(t *template.Template) map[string]string {
	vars := map[string]string{}
	for _, f := range t.Fields {
		if f.Type != "credential" {
			vars[f.Key] = "value"
		}
	}
	return vars
}

func TestBuiltInTemplates(t *testing.T) {
	loader, err := template.NewLoader()
	if err != nil {
		t.Fatal(err)
	}
	all := loader.List(nil)
	if len(all) == 0 {
		t.Fatal("no templates")
	}
	for _, s := range all {
		t.Run(s.Slug, func(t *testing.T) {
			tmpl, err := loader.Get(s.Slug)
			if err != nil {
				t.Fatal(err)
			}
			// An image without the namespace draws nothing.
			if !strings.Contains(s.Icon, `xmlns="http://www.w3.org/2000/svg"`) {
				t.Error("the icon is no SVG")
			}
			if tmpl.Name == "" || tmpl.Description == "" || tmpl.DefaultVersion == "" {
				t.Error("name, description and default_version are required")
			}
			for _, version := range tmpl.Versions {
				res, err := tmpl.Resolve(values(tmpl), version, tmpl.Exposable)
				if err != nil {
					t.Fatal(err)
				}
				// Refuses unknown fields, like a manifest a user writes.
				normalized, err := manifest.Normalize([]byte(res.ManifestJSON))
				if err != nil {
					t.Fatal(err)
				}
				var m manifest.ServiceManifest
				if err := json.Unmarshal([]byte(normalized), &m); err != nil {
					t.Fatal(err)
				}
				if _, err := manifest.Resolve(&m); err != nil {
					t.Fatal(err)
				}
				for _, f := range tmpl.Fields {
					if strings.Contains(res.ManifestJSON, "{"+f.Key+"}") {
						t.Errorf("placeholder {%s} is left", f.Key)
					}
				}
				// Blue-green would run two containers on the same data.
				sc := m.Spec.Scaling
				if len(m.Spec.Container.Volumes) > 0 && (sc == nil || sc.Strategy != "recreate") {
					t.Error("a template with volumes needs the strategy recreate")
				}
			}
		})
	}
}

func TestExpose(t *testing.T) {
	loader, err := template.NewLoader()
	if err != nil {
		t.Fatal(err)
	}
	exposed := func(slug string, vars map[string]string, expose bool) (*manifest.ExposeSpec, error) {
		tmpl, err := loader.Get(slug)
		if err != nil {
			t.Fatal(err)
		}
		res, err := tmpl.Resolve(vars, "", expose)
		if err != nil {
			return nil, err
		}
		var m manifest.ServiceManifest
		if err := json.Unmarshal([]byte(res.ManifestJSON), &m); err != nil {
			t.Fatal(err)
		}
		return m.Spec.Expose, nil
	}
	domain := map[string]string{"service_name": "a", "domain": "a.example.com"}

	if e, err := exposed("whoami", domain, true); err != nil || e == nil || e.Domain != "a.example.com" {
		t.Errorf("exposed: %+v, %v", e, err)
	}
	if e, err := exposed("whoami", domain, false); err != nil || e != nil {
		t.Errorf("not exposed: %+v, %v", e, err)
	}
	for name, vars := range map[string]map[string]string{"no domain": {}, "an empty domain": {"domain": ""}} {
		if _, err := exposed("whoami", vars, true); !errors.Is(err, template.ErrExpose) {
			t.Errorf("%s: %v", name, err)
		}
	}
	closed, err := template.Load(fstest.MapFS{"tools/app.yaml": {Data: []byte(minimal)}, "tools/app.svg": svg})
	if err != nil {
		t.Fatal(err)
	}
	plain, err := closed.Get("app")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := plain.Resolve(domain, "", true); !errors.Is(err, template.ErrExpose) {
		t.Errorf("a template without expose: %v", err)
	}
	if e, err := exposed("mysql", domain, true); err != nil || e == nil || e.Protocol != "mysql" {
		t.Errorf("a database: %+v, %v", e, err)
	}
}

var svg = &fstest.MapFile{Data: []byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`)}

const minimal = `slug: app
name: App
fields: []
manifest:
  metadata:
    name: "{name}"
`

func TestValuesCannotChangeTheStructure(t *testing.T) {
	loader, err := template.Load(fstest.MapFS{"tools/app.yaml": {Data: []byte(minimal)}, "tools/app.svg": svg})
	if err != nil {
		t.Fatal(err)
	}
	tmpl, err := loader.Get("app")
	if err != nil {
		t.Fatal(err)
	}
	const value = `a", "labels": {"x": "y`
	res, err := tmpl.Resolve(map[string]string{"name": value}, "", false)
	if err != nil {
		t.Fatal(err)
	}
	var m manifest.ServiceManifest
	if err := json.Unmarshal([]byte(res.ManifestJSON), &m); err != nil {
		t.Fatal(err)
	}
	if m.Metadata.Name != value || len(m.Metadata.Labels) != 0 {
		t.Errorf("metadata = %+v", m.Metadata)
	}
	if tmpl.Category != "tools" {
		t.Errorf("category = %q", tmpl.Category)
	}
}

func TestLoadRefuses(t *testing.T) {
	file := func(text string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(text)} }
	for name, files := range map[string]fstest.MapFS{
		"an unknown field": {"a/app.yaml": file(minimal + "extra: 1\n"), "a/app.svg": svg},
		"another slug":     {"a/other.yaml": file(minimal), "a/other.svg": svg},
		"a slug twice": {
			"a/app.yaml": file(minimal), "a/app.svg": svg,
			"b/app.yaml": file(minimal), "b/app.svg": svg,
		},
		"a template without an icon": {"a/app.yaml": file(minimal)},
	} {
		if _, err := template.Load(files); err == nil {
			t.Errorf("%s is accepted", name)
		}
	}
}
