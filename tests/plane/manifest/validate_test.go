package manifest_test

import (
	"testing"

	"github.com/codifystudios/tidefly/internal/plane/manifest"
)

func TestManifestsThatAreRefused(t *testing.T) {
	type broken func(m *manifest.ServiceManifest)
	cases := map[string]broken{
		"version":  func(m *manifest.ServiceManifest) { m.APIVersion = "v2" },
		"kind":     func(m *manifest.ServiceManifest) { m.Kind = "job" },
		"name":     func(m *manifest.ServiceManifest) { m.Metadata.Name = "" },
		"no image": func(m *manifest.ServiceManifest) { m.Spec.Container.Image = "" },
		"image and build": func(m *manifest.ServiceManifest) {
			m.Spec.Container.Build = &manifest.BuildSpec{DockerfileInline: "FROM nginx"}
		},
		"empty build": func(m *manifest.ServiceManifest) {
			m.Spec.Container.Image, m.Spec.Container.Build = "", &manifest.BuildSpec{}
		},
		"protocol": func(m *manifest.ServiceManifest) {
			m.Spec.Expose = &manifest.ExposeSpec{Protocol: "udp"}
		},
		"restart":  func(m *manifest.ServiceManifest) { m.Spec.Scaling = &manifest.ScalingSpec{Restart: "sometimes"} },
		"strategy": func(m *manifest.ServiceManifest) { m.Spec.Scaling = &manifest.ScalingSpec{Strategy: "canary"} },
		"restarts": func(m *manifest.ServiceManifest) {
			m.Spec.Scaling = &manifest.ScalingSpec{Restart: "never", MaxRestarts: 3}
		},
		"metric": func(m *manifest.ServiceManifest) {
			m.Spec.Scaling = &manifest.ScalingSpec{Autoscaling: &manifest.AutoscalingSpec{Enabled: true, Metric: "disk"}}
		},
		"bounds": func(m *manifest.ServiceManifest) {
			m.Spec.Scaling = &manifest.ScalingSpec{
				Autoscaling: &manifest.AutoscalingSpec{Enabled: true, Metric: "cpu", Min: 3, Max: 1},
			}
		},
		"cron": func(m *manifest.ServiceManifest) {
			m.Spec.Maintenance = &manifest.MaintenanceSpec{RestartCron: "now and then"}
		},
		"dependency": func(m *manifest.ServiceManifest) {
			m.Spec.DependsOn = []manifest.Dependency{{Name: "db", Condition: "maybe"}}
		},
		"value and secret": func(m *manifest.ServiceManifest) {
			m.Spec.Container.Env = []manifest.EnvVar{{Name: "A", Value: "b", Secret: "c"}}
		},
	}
	for name, change := range cases {
		m := &manifest.ServiceManifest{
			APIVersion: "tidefly/v1",
			Kind:       "service",
			Metadata:   manifest.Metadata{Name: "web"},
			Spec:       manifest.ServiceSpec{Container: manifest.ContainerSpec{Image: "nginx:1.29"}},
		}
		if _, err := manifest.Resolve(m); err != nil {
			t.Fatalf("the manifest the cases start from: %v", err)
		}
		change(m)
		if _, err := manifest.Resolve(m); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
