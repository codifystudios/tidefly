package converter

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/manifest"
	"gopkg.in/yaml.v3"
)

func convertCompose(input ConvertInput) (*Result, error) {
	if input.ComposeYAML == "" {
		return nil, fmt.Errorf("compose converter: compose yaml is required")
	}

	var cf composeFile
	if err := yaml.Unmarshal([]byte(input.ComposeYAML), &cf); err != nil {
		return nil, fmt.Errorf("compose converter: parse yaml: %w", err)
	}
	if len(cf.Services) == 0 {
		return nil, fmt.Errorf("compose converter: no services found")
	}

	stackName := input.StackName
	if stackName == "" {
		stackName = input.Name
	}
	if stackName == "" {
		stackName = "stack"
	}

	var manifests []*manifest.ServiceManifest

	// A domain routes to one service only.
	web := ""
	if input.Domain != "" {
		web = webService(cf.Services)
	}

	for _, svcName := range slices.Sorted(maps.Keys(cf.Services)) {
		svc := cf.Services[svcName]
		if svc.Image == "" {
			return nil, fmt.Errorf("compose converter: service %q has no image; building from compose is not supported", svcName)
		}

		name := dnsName(stackName + "-" + svcName)
		env, err := composeEnv(svc)
		if err != nil {
			return nil, fmt.Errorf("compose converter: service %q: %w", svcName, err)
		}
		volumes, err := parseComposeVolumes(svc.Volumes, stackName)
		if err != nil {
			return nil, fmt.Errorf("compose converter: service %q: %w", svcName, err)
		}
		dependsOn, err := parseComposeDependsOn(svc.DependsOn, cf.Services, stackName)
		if err != nil {
			return nil, fmt.Errorf("compose converter: service %q: %w", svcName, err)
		}

		restart := restartPolicy(svc.Restart)

		m := &manifest.ServiceManifest{
			APIVersion: apiVersion,
			Kind:       kindService,
			Metadata: manifest.Metadata{
				Name: name,
				Labels: map[string]string{
					"tidefly.source":    string(SourceCompose),
					"tidefly.stack":     stackName,
					"tidefly.stack-svc": svcName,
				},
			},
			Spec: manifest.ServiceSpec{
				Container: manifest.ContainerSpec{
					Image:     svc.Image,
					Env:       env,
					Volumes:   volumes,
					Command:   svc.Command,
					Resources: composeResources(svc),
				},
				Scaling: &manifest.ScalingSpec{
					Replicas: 1,
					Restart:  restart,
					Strategy: "rolling",
				},
				DependsOn: dependsOn,
			},
		}

		if len(cf.Services) > 1 {
			m.Spec.Link = &runtime.NetworkLink{Network: stackNetwork(input.ProjectID, stackName), Alias: svcName}
		}

		if input.Expose && len(svc.Ports) > 0 && (web == "" || web == svcName) {
			m.Spec.Expose = &manifest.ExposeSpec{
				Port:   firstContainerPort(svc.Ports),
				Domain: input.Domain,
				TLS:    true,
			}
		}

		if err := manifest.CheckResources(m.Spec.Container.Resources); err != nil {
			return nil, fmt.Errorf("compose converter: service %q: %w", svcName, err)
		}

		if svc.Healthcheck != nil && len(svc.Healthcheck.Test) > 0 {
			m.Spec.Health = &manifest.HealthSpec{
				Test:        svc.Healthcheck.Test,
				StartPeriod: svc.Healthcheck.StartPeriod,
				Interval:    svc.Healthcheck.Interval,
				Timeout:     svc.Healthcheck.Timeout,
				Retries:     svc.Healthcheck.Retries,
			}
		} else {
			// A guessed port check would call most services unhealthy.
			m.Spec.Health = &manifest.HealthSpec{FromImage: true}
		}

		manifests = append(manifests, m)
	}

	runOnce(manifests, cf.Services, stackName)
	return &Result{Manifests: manifests}, nil
}

// composeEnv is the environment of a service. A project secret replaces a
// variable of the same name.
func composeEnv(svc composeService) ([]manifest.EnvVar, error) {
	secrets, err := manifest.SecretVariables(svc.Secrets)
	if err != nil {
		return nil, err
	}
	env := slices.DeleteFunc(parseComposeEnv(svc.Environment), func(e manifest.EnvVar) bool {
		_, secret := svc.Secrets[e.Name]
		return secret
	})
	return append(env, secrets...), nil
}

func parseComposeEnv(raw any) []manifest.EnvVar {
	if raw == nil {
		return nil
	}
	var result []manifest.EnvVar
	switch v := raw.(type) {
	case []any:
		for _, item := range v {
			s, ok := item.(string)
			if !ok {
				continue
			}
			parts := strings.SplitN(s, "=", 2)
			if len(parts) == 2 {
				result = append(result, manifest.EnvVar{Name: parts[0], Value: parts[1]})
			} else {
				result = append(result, manifest.EnvVar{Name: parts[0]})
			}
		}
	case map[string]any:
		for key, val := range v {
			if val == nil {
				result = append(result, manifest.EnvVar{Name: key})
			} else {
				result = append(result, manifest.EnvVar{Name: key, Value: fmt.Sprintf("%v", val)})
			}
		}
	}
	return result
}

// parseComposeVolumes maps named volumes into the stack. Host paths are refused.
func parseComposeVolumes(volumes []composeVolume, stackName string) ([]manifest.VolumeSpec, error) {
	var result []manifest.VolumeSpec
	for _, v := range volumes {
		if v.Source == "" {
			continue
		}
		if strings.ContainsAny(v.Source[:1], "/.~$") {
			return nil, fmt.Errorf("host path %q is not supported, use a named volume", v.Source)
		}
		result = append(result, manifest.VolumeSpec{
			Name:      stackName + "_" + v.Source,
			MountPath: v.Target,
			ReadOnly:  v.ReadOnly,
		})
	}
	return result, nil
}

func firstContainerPort(ports []composePort) int {
	for _, p := range ports {
		if p > 0 {
			return int(p)
		}
	}
	return 0
}
