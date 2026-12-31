package nodes

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"strconv"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/workerlink"
)

// The ports of containers on a worker. They lie below the range a system hands
// out by itself, so a container has the same one after every start and no other
// program gets it in between.
const (
	FirstPort = 20000
	LastPort  = 29999
)

// LabelHostPort records the port of a container, a stopped one lists none.
const LabelHostPort = workerlink.LabelHostPort

// Another program may hold a port, only trying tells.
const portTries = 5

var errNoPort = errors.New("no free port on the worker")

// fixedPorts gives every published port of a new container a number of its own.
type fixedPorts struct{ runtime.Runtime }

// FixedPorts wraps the runtime of a worker.
func FixedPorts(rt runtime.Runtime) runtime.Runtime { return fixedPorts{rt} }

func (f fixedPorts) CreateContainer(ctx context.Context, spec runtime.ContainerSpec) error {
	// A service publishes one port.
	if len(spec.Ports) != 1 || spec.Ports[0].HostPort != "" {
		return f.Runtime.CreateContainer(ctx, spec)
	}
	containers, err := f.ListAllContainers(ctx)
	if err != nil {
		return fmt.Errorf("list containers: %w", err)
	}
	used := map[string]bool{}
	for _, c := range containers {
		used[c.Labels[LabelHostPort]] = true
	}

	// A random start keeps two deploys at once apart.
	next, size := rand.IntN(LastPort-FirstPort+1), LastPort-FirstPort+1
	for try, seen := 1, 0; seen < size; seen++ {
		port := strconv.Itoa(FirstPort + (next+seen)%size)
		if used[port] {
			continue
		}
		spec.Ports = slices.Clone(spec.Ports)
		spec.Ports[0].HostPort = port
		if spec.Labels == nil {
			spec.Labels = map[string]string{}
		}
		spec.Labels[LabelHostPort] = port

		err := f.Runtime.CreateContainer(ctx, spec)
		if !runtime.PortTaken(err) || try == portTries {
			return err
		}
		try++
	}
	return errNoPort
}
