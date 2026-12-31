package manifest

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"gopkg.in/yaml.v3"
)

const (
	apiVersion  = "tidefly/v1"
	kindService = "service"
	kindStack   = "stack"
)

// Normalize reads a manifest a user wrote, as YAML or JSON, and returns it as
// JSON. Unknown fields are refused. Stored manifests are not read with it, so
// that they stay readable when fields change.
func Normalize(data []byte) (string, error) {
	isJSON := bytes.HasPrefix(bytes.TrimSpace(data), []byte("{"))
	var head struct {
		APIVersion string `json:"apiVersion" yaml:"apiVersion"`
		Kind       string `json:"kind" yaml:"kind"`
	}
	var err error
	if isJSON {
		err = json.Unmarshal(data, &head)
	} else {
		err = yaml.Unmarshal(data, &head)
	}
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrInvalidManifest, err)
	}
	if head.APIVersion != apiVersion {
		return "", fmt.Errorf("%w: apiVersion must be %q", ErrInvalidManifest, apiVersion)
	}

	var out any
	switch head.Kind {
	case kindService:
		out = &ServiceManifest{}
	case kindStack:
		out = &StackManifest{}
	default:
		return "", fmt.Errorf("%w: kind must be %q or %q", ErrInvalidManifest, kindService, kindStack)
	}
	if isJSON {
		err = decodeJSON(data, out)
	} else {
		err = decodeYAML(data, out)
	}
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrInvalidManifest, err)
	}
	if s, ok := out.(*ServiceManifest); ok {
		if s.Spec.Link != nil {
			return "", fmt.Errorf("%w: unknown field %q", ErrInvalidManifest, "link")
		}
		if err := CheckResources(s.Spec.Container.Resources); err != nil {
			return "", err
		}
		if err := checkEnv(s.Spec.Container.Env); err != nil {
			return "", err
		}
		if x := s.Spec.Expose; x != nil && x.Allow != nil {
			if x.Allow, err = CheckAllow(x.Allow); err != nil {
				return "", err
			}
		}
	}
	normalized, err := json.Marshal(out)
	return string(normalized), err
}

func decodeJSON(data []byte, out any) error {
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err := d.Decode(out); err != nil {
		return err
	}
	if _, err := d.Token(); !errors.Is(err, io.EOF) {
		return errors.New("more than one document")
	}
	return nil
}

func decodeYAML(data []byte, out any) error {
	d := yaml.NewDecoder(bytes.NewReader(data))
	d.KnownFields(true)
	if err := d.Decode(out); err != nil {
		return err
	}
	if err := d.Decode(new(yaml.Node)); !errors.Is(err, io.EOF) {
		return errors.New("more than one document")
	}
	return nil
}
