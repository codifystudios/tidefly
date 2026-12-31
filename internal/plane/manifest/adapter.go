// Package manifest defines the Tidefly service manifest schema, resolver, and adapter.
package manifest

import (
	"strings"
	"time"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
)

// toContainerSpec converts a ResolvedManifest into a runtime.ContainerSpec.
func toContainerSpec(r *ResolvedManifest, networkName string, isPodman bool) (runtime.ContainerSpec, error) {
	image := qualifyImageManifest(r.Container.Image, isPodman)

	env, hidden, err := secretEnv(r.Container)
	if err != nil {
		return runtime.ContainerSpec{}, err
	}

	volumes := make([]runtime.VolumeMount, 0, len(r.Container.Volumes))
	for _, v := range r.Container.Volumes {
		volumes = append(volumes, runtime.VolumeMount{Name: v.Name, Mount: v.MountPath, ReadOnly: v.ReadOnly})
	}

	hc := toHealthcheck(r.Health, r.Expose.Port)

	labels := make(map[string]string, len(r.Labels))
	for k, v := range r.Labels {
		labels[k] = v
	}
	if r.Expose.Domain != "" {
		labels["tidefly.domain"] = r.Expose.Domain
	}
	labels["tidefly.port"] = itoa(r.Expose.Port)

	if r.Build != nil {
		if r.Build.IsGit {
			labels["tidefly.source"] = "git"
			labels["tidefly.git-url"] = r.Build.GitURL
			labels["tidefly.git-branch"] = r.Build.Branch
			labels["tidefly.dockerfile-path"] = r.Build.DockerfilePath
		} else if r.Build.DockerfileInline != "" {
			labels["tidefly.source"] = "dockerfile"
		}
		labels["tidefly.build-tag"] = r.Build.Tag
	}

	if len(hidden) > 0 {
		labels[LabelSecretEnv] = strings.Join(hidden, ",")
	} else {
		delete(labels, LabelSecretEnv)
	}

	restart := mapRestartPolicy(r.Scaling.Restart)
	// Only this policy takes a limit. The reconciler still goes by the declared one.
	if r.Scaling.MaxRestarts > 0 {
		restart = onFailure
	}

	return runtime.ContainerSpec{
		Name:        r.Name,
		Image:       image,
		Args:        r.Container.Command,
		Env:         env,
		Ports:       nil,
		Volumes:     volumes,
		Labels:      labels,
		Healthcheck: hc,
		Restart:     restart,
		MaxRestarts: r.Scaling.MaxRestarts,
		Network:     networkName,
		Link:        r.Link,
		Resources:   localResources(r.Container.Resources),
	}, nil
}

func toHealthcheck(h ResolvedHealth, port int) *runtime.Healthcheck {
	interval := parseDurationManifest(h.Interval)
	timeout := parseDurationManifest(h.Timeout)
	startPeriod := parseDurationManifest(h.StartupGrace)

	var test []string

	if h.FromImage {
		return nil
	}

	switch {
	case len(h.Test) > 0:
		// Raw Docker healthcheck command — use as-is
		test = h.Test
	case h.HTTP != "":
		url := "http://localhost"
		if port > 0 {
			url = "http://localhost:" + itoa(port)
		}
		url += h.HTTP
		test = []string{"CMD-SHELL", "wget -qO- " + url + " || exit 1"}
	case h.TCP:
		test = []string{"CMD-SHELL", "nc -z localhost " + itoa(port) + " || exit 1"}
	default:
		return nil
	}

	return &runtime.Healthcheck{
		Test:        test,
		Interval:    interval,
		Timeout:     timeout,
		Retries:     h.Retries,
		StartPeriod: startPeriod,
	}
}

func mapRestartPolicy(r string) string {
	switch r {
	case "always":
		return "unless-stopped"
	case onFailure:
		return onFailure
	case "never":
		return "no"
	default:
		return "unless-stopped"
	}
}

func qualifyImageManifest(image string, isPodman bool) string {
	if !isPodman {
		return image
	}
	parts := strings.SplitN(image, "/", 2)
	if len(parts) == 2 {
		first := parts[0]
		if strings.Contains(first, ".") || strings.Contains(first, ":") || first == "localhost" {
			return image
		}
	}
	return "docker.io/" + image
}

func parseDurationManifest(s string) time.Duration {
	d, _ := time.ParseDuration(s)
	return d
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	buf := make([]byte, 0, 10)
	neg := n < 0
	if neg {
		n = -n
	}
	for n > 0 {
		buf = append([]byte{byte('0' + n%10)}, buf...)
		n /= 10
	}
	if neg {
		buf = append([]byte{'-'}, buf...)
	}
	return string(buf)
}
