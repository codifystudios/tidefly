package converter

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/manifest"
)

type gitDetection struct {
	hasDockerfile  bool
	hasCompose     bool
	composeYAML    string
	dockerfilePath string
}

func convertGit(_ context.Context, input ConvertInput) (*Result, error) {
	if input.GitURL == "" {
		return nil, fmt.Errorf("git converter: git_url is required")
	}

	branch := input.Branch
	if branch == "" {
		branch = "main"
	}

	name := input.Name
	if name == "" {
		name = repoToName(input.GitURL)
	}

	tmpDir, cleanup, err := clone(input.GitURL, branch, input.GitToken)
	if err != nil {
		return nil, fmt.Errorf("git converter: %w", err)
	}
	defer cleanup()

	det, err := detectInRepo(tmpDir)
	if err != nil {
		return nil, err
	}

	switch {
	case det.hasCompose:
		if len(input.Env) > 0 {
			return nil, fmt.Errorf("%w: the repository has a Compose file, set the variables there", manifest.ErrInvalidManifest)
		}
		composeInput := input
		composeInput.Type = SourceCompose
		composeInput.ComposeYAML = det.composeYAML
		composeInput.Name = name
		result, err := convertCompose(composeInput)
		if err != nil {
			return nil, err
		}
		for _, m := range result.Manifests {
			m.Metadata.Labels["tidefly.git-url"] = input.GitURL
			m.Metadata.Labels["tidefly.git-branch"] = branch
		}
		return result, nil

	case det.hasDockerfile:
		buildTag := fmt.Sprintf("localhost/tidefly/%s:latest", name)

		// Build tar context now while tmpDir still exists
		tarBuf, err := PackContext(tmpDir, det.dockerfilePath, runtime.MaxContextBytes)
		if err != nil {
			return nil, fmt.Errorf("git converter: pack repository: %w", err)
		}

		m := &manifest.ServiceManifest{
			APIVersion: apiVersion,
			Kind:       kindService,
			Metadata: manifest.Metadata{
				Name: name,
				Labels: map[string]string{
					"tidefly.source":          string(SourceGit),
					"tidefly.git-url":         input.GitURL,
					"tidefly.git-branch":      branch,
					"tidefly.dockerfile-path": det.dockerfilePath,
					"tidefly.build-tag":       buildTag,
				},
			},
			Spec: manifest.ServiceSpec{
				Container: manifest.ContainerSpec{
					Image: buildTag,
					Env:   input.Env,
				},
			},
		}

		if input.Expose || input.Domain != "" {
			m.Spec.Expose = &manifest.ExposeSpec{
				Port:     input.Port,
				Domain:   input.Domain,
				TLS:      true,
				Protocol: input.Protocol,
			}
		}

		return &Result{
			Manifests:      []*manifest.ServiceManifest{m},
			BuildRequired:  true,
			BuildTag:       buildTag,
			BuildContext:   tarBuf,
			DockerfilePath: det.dockerfilePath,
			GitURL:         input.GitURL,
			Branch:         branch,
			GitToken:       input.GitToken,
		}, nil

	default:
		return nil, fmt.Errorf("git converter: no Dockerfile or docker-compose.yml found in %q (branch: %s)", input.GitURL, branch)
	}
}

func detectInRepo(dir string) (*gitDetection, error) {
	det := &gitDetection{}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()

	for _, name := range []string{"docker-compose.yml", "docker-compose.yaml", "compose.yml", "compose.yaml"} {
		data, err := root.ReadFile(name)
		if err == nil {
			det.hasCompose = true
			det.composeYAML = string(data)
			break
		}
	}

	for _, name := range []string{"Dockerfile", "dockerfile", "Dockerfile.prod"} {
		if _, err := root.Lstat(name); err == nil {
			det.hasDockerfile = true
			det.dockerfilePath = name
			break
		}
	}

	return det, nil
}

func repoToName(gitURL string) string {
	base := strings.TrimSuffix(gitURL, ".git")
	parts := strings.Split(base, "/")
	name := parts[len(parts)-1]
	if name == "" {
		return "service"
	}
	return dnsName(name)
}
