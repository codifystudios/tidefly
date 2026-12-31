package converter

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/google/shlex"
	"gopkg.in/yaml.v3"
)

type composeFile struct {
	Services map[string]composeService `yaml:"services"`
}

type composeService struct {
	Image          string              `yaml:"image"`
	Ports          []composePort       `yaml:"ports"`
	Environment    any                 `yaml:"environment"`
	Secrets        map[string]string   `yaml:"x-tidefly-secrets"`
	Volumes        []composeVolume     `yaml:"volumes"`
	Restart        string              `yaml:"restart"`
	DependsOn      any                 `yaml:"depends_on"`
	Command        composeCommand      `yaml:"command"`
	Healthcheck    *composeHealthcheck `yaml:"healthcheck"`
	MemLimit       composeBytes        `yaml:"mem_limit"`
	MemReservation composeBytes        `yaml:"mem_reservation"`
	CPUs           composeCPUs         `yaml:"cpus"`
	Deploy         struct {
		Resources struct {
			Limits       composeAmounts `yaml:"limits"`
			Reservations composeAmounts `yaml:"reservations"`
		} `yaml:"resources"`
	} `yaml:"deploy"`
}

type composeHealthcheck struct {
	Test        composeTest `yaml:"test"`
	Interval    string      `yaml:"interval"`
	Timeout     string      `yaml:"timeout"`
	Retries     int         `yaml:"retries"`
	StartPeriod string      `yaml:"start_period"`
}

// composeCommand accepts a list or a string of shell words.
type composeCommand []string

func (c *composeCommand) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind != yaml.ScalarNode {
		return n.Decode((*[]string)(c))
	}
	words, err := shlex.Split(n.Value)
	if err != nil {
		return fmt.Errorf("command: %w", err)
	}
	*c = words
	return nil
}

// composeTest accepts a list or a string, which runs in a shell.
type composeTest []string

func (t *composeTest) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind != yaml.ScalarNode {
		return n.Decode((*[]string)(t))
	}
	*t = composeTest{"CMD-SHELL", n.Value}
	return nil
}

// composePort is the container side of a published port.
type composePort int

func (p *composePort) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.MappingNode {
		var long struct {
			Target int `yaml:"target"`
		}
		if err := n.Decode(&long); err != nil {
			return err
		}
		*p = composePort(long.Target)
		return nil
	}
	parts := strings.Split(n.Value, ":")
	target, _, _ := strings.Cut(parts[len(parts)-1], "/")
	// Ranges are left at zero and skipped.
	if port, err := strconv.Atoi(target); err == nil {
		*p = composePort(port)
	}
	return nil
}

type composeVolume struct {
	Source   string `yaml:"source"`
	Target   string `yaml:"target"`
	ReadOnly bool   `yaml:"read_only"`
}

func (v *composeVolume) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.MappingNode {
		type long composeVolume
		return n.Decode((*long)(v))
	}
	parts := strings.Split(n.Value, ":")
	if len(parts) < 2 {
		return nil // anonymous volume
	}
	v.Source, v.Target = parts[0], parts[1]
	v.ReadOnly = len(parts) > 2 && strings.Contains(","+parts[2]+",", ",ro,")
	return nil
}
