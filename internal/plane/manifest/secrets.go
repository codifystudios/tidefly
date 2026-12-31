package manifest

import (
	"context"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
	"gorm.io/gorm"

	"github.com/codifystudios/tidefly/internal/plane/models"
)

// LabelSecretEnv names the variables of a container that hold secrets, so that
// their values are not shown.
const LabelSecretEnv = "tidefly.secret-env"

// SecretName is what a secret may be called.
var SecretName = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]{0,127}$`)

// SecretNames lists the secrets env refers to.
func SecretNames(env []EnvVar) []string {
	var names []string
	for _, e := range env {
		if e.Secret != "" && !slices.Contains(names, e.Secret) {
			names = append(names, e.Secret)
		}
	}
	return names
}

func checkEnv(env []EnvVar) error {
	for _, e := range env {
		switch {
		case e.Name == "" || strings.ContainsAny(e.Name, "=\x00"):
			return fmt.Errorf("%w: env %q: not a variable name", ErrInvalidManifest, e.Name)
		case e.Secret == "":
		case e.Value != "":
			return fmt.Errorf("%w: env %q: give value or secret, not both", ErrInvalidManifest, e.Name)
		case !SecretName.MatchString(e.Secret):
			return fmt.Errorf("%w: env %q: invalid secret name", ErrInvalidManifest, e.Name)
		}
	}
	return nil
}

// CheckDeployEnv refuses variables a deployment cannot take.
func CheckDeployEnv(in DeployInput) error {
	if len(in.Env) == 0 {
		return nil
	}
	if in.Manifest != "" || in.ManifestJSON != "" || in.ComposeYAML != "" {
		return fmt.Errorf("%w: env goes with image, git_url and dockerfile: put it into the manifest", ErrInvalidManifest)
	}
	return checkEnv(in.Env)
}

// CheckSecrets refuses references to secrets the project does not have, before
// a job runs into them.
func CheckSecrets(ctx context.Context, db *gorm.DB, projectID string, env []EnvVar) error {
	names := SecretNames(env)
	if len(names) == 0 {
		return nil
	}
	var known []string
	err := db.WithContext(ctx).Model(&models.ProjectSecret{}).
		Where("project_id = ? AND name IN ?", projectID, names).Pluck("name", &known).Error
	if err != nil {
		return fmt.Errorf("look up secrets: %w", err)
	}
	missing := slices.DeleteFunc(names, func(n string) bool { return slices.Contains(known, n) })
	if len(missing) > 0 {
		return fmt.Errorf("%w: the project has no secret %s", ErrInvalidManifest, strings.Join(missing, ", "))
	}
	return nil
}

// secretEnv returns the variables of a container and the names of those that
// hold a secret. A secret whose value was not filled in is an error: the
// container would start with an empty variable.
func secretEnv(c ResolvedContainer) (env []string, hidden []string, err error) {
	env = make([]string, 0, len(c.Env))
	for _, e := range c.Env {
		value := e.Value
		if e.Secret != "" {
			var ok bool
			if value, ok = c.Secrets[e.Secret]; !ok {
				return nil, nil, fmt.Errorf("env %q: secret %q was not filled in", e.Name, e.Secret)
			}
			hidden = append(hidden, e.Name)
		}
		env = append(env, e.Name+"="+value)
	}
	return env, hidden, nil
}

// SecretVariables reads the x-tidefly-secrets of a Compose service, which maps
// variable names to secrets of the project.
func SecretVariables(refs map[string]string) ([]EnvVar, error) {
	env := make([]EnvVar, 0, len(refs))
	for _, name := range slices.Sorted(maps.Keys(refs)) {
		if refs[name] == "" {
			return nil, fmt.Errorf("%w: env %q: name a secret", ErrInvalidManifest, name)
		}
		env = append(env, EnvVar{Name: name, Secret: refs[name]})
	}
	return env, checkEnv(env)
}

// ComposeSecrets returns the secret variables of all services of a Compose
// file, so that a deployment can be refused before its job runs.
func ComposeSecrets(content string) ([]EnvVar, error) {
	var file struct {
		Services map[string]struct {
			Secrets map[string]string `yaml:"x-tidefly-secrets"`
		} `yaml:"services"`
	}
	if err := yaml.Unmarshal([]byte(content), &file); err != nil {
		return nil, fmt.Errorf("%w: compose: %w", ErrInvalidManifest, err)
	}
	var all []EnvVar
	for _, name := range slices.Sorted(maps.Keys(file.Services)) {
		env, err := SecretVariables(file.Services[name].Secrets)
		if err != nil {
			return nil, fmt.Errorf("service %q: %w", name, err)
		}
		all = append(all, env...)
	}
	return all, nil
}
