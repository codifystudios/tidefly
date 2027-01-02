package testkit

import (
	"context"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
)

func image(ref string) runtime.Image {
	return runtime.Image{ID: ref, Tags: []string{ref}, Size: 1 << 20, Created: time.Now()}
}

// managed is what the runtimes label the objects the plane asks them for.
func managed() map[string]string {
	return map[string]string{runtime.LabelManaged: runtime.LabelTrue}
}

// addImage remembers an image under its reference, which is its ID too.
func (r *Runtime) addImage(method, ref string) error {
	unlock, err := r.lock(method)
	defer unlock()
	if err != nil {
		return err
	}
	r.images[ref] = image(ref)
	return nil
}

func (r *Runtime) PullImage(_ context.Context, ref string) error { return r.addImage("PullImage", ref) }
func (r *Runtime) RefreshImage(_ context.Context, ref string) error {
	return r.addImage("RefreshImage", ref)
}

func (r *Runtime) BuildImage(_ context.Context, tag, _ string, _ runtime.BuildOptions) error {
	return r.addImage("BuildImage", tag)
}

func (r *Runtime) BuildImageFromContext(
	_ context.Context, tag string, _ runtime.BuildOptions, buildContext io.Reader,
) error {
	if _, err := io.Copy(io.Discard, buildContext); err != nil {
		return err
	}
	return r.addImage("BuildImageFromContext", tag)
}

func (r *Runtime) InspectImage(_ context.Context, tag string) (*runtime.ImageInspect, error) {
	unlock, err := r.lock("InspectImage")
	defer unlock()
	return &runtime.ImageInspect{}, err
}

func (r *Runtime) ImageID(_ context.Context, ref string) (string, error) {
	unlock, err := r.lock("ImageID")
	defer unlock()
	return r.images[ref].ID, err
}

func (r *Runtime) ListImages(context.Context) ([]runtime.Image, error) {
	unlock, err := r.lock("ListImages")
	defer unlock()
	var out []runtime.Image
	for _, i := range r.images {
		out = append(out, i)
	}
	slices.SortFunc(out, func(a, b runtime.Image) int { return strings.Compare(a.ID, b.ID) })
	return out, err
}

func (r *Runtime) DeleteImage(_ context.Context, id string, _ bool) error {
	unlock, err := r.lock("DeleteImage")
	defer unlock()
	if err != nil {
		return err
	}
	if _, ok := r.images[id]; !ok {
		return errMissing
	}
	delete(r.images, id)
	return nil
}

func (r *Runtime) ListVolumes(context.Context) ([]runtime.Volume, error) {
	unlock, err := r.lock("ListVolumes")
	defer unlock()
	var out []runtime.Volume
	for _, v := range r.volumes {
		out = append(out, v)
	}
	slices.SortFunc(out, func(a, b runtime.Volume) int { return strings.Compare(a.Name, b.Name) })
	return out, err
}

func (r *Runtime) CreateVolume(_ context.Context, name string) error {
	unlock, err := r.lock("CreateVolume")
	defer unlock()
	if err != nil {
		return err
	}
	r.volumes[name] = runtime.Volume{Name: name, Driver: "local", Labels: managed(), CreatedAt: time.Now()}
	return nil
}

func (r *Runtime) DeleteVolume(_ context.Context, name string) error {
	unlock, err := r.lock("DeleteVolume")
	defer unlock()
	if err != nil {
		return err
	}
	if _, ok := r.volumes[name]; !ok {
		return errMissing
	}
	delete(r.volumes, name)
	return nil
}

func (r *Runtime) ListNetworks(context.Context) ([]runtime.Network, error) {
	unlock, err := r.lock("ListNetworks")
	defer unlock()
	var out []runtime.Network
	for _, n := range r.networks {
		out = append(out, n)
	}
	slices.SortFunc(out, func(a, b runtime.Network) int { return strings.Compare(a.Name, b.Name) })
	return out, err
}

func (r *Runtime) GetNetwork(_ context.Context, id string) (*runtime.Network, error) {
	unlock, err := r.lock("GetNetwork")
	defer unlock()
	if err != nil {
		return nil, err
	}
	n, ok := r.networks[id]
	if !ok {
		return nil, errMissing
	}
	return &n, nil
}

func (r *Runtime) CreateNetwork(_ context.Context, name string) error {
	unlock, err := r.lock("CreateNetwork")
	defer unlock()
	if err != nil {
		return err
	}
	r.networks[name] = runtime.Network{ID: name, Name: name, Driver: "bridge", Scope: "local", Labels: managed()}
	return nil
}

func (r *Runtime) DeleteNetwork(_ context.Context, id string) error {
	unlock, err := r.lock("DeleteNetwork")
	defer unlock()
	if err != nil {
		return err
	}
	if _, ok := r.networks[id]; !ok {
		return errMissing
	}
	delete(r.networks, id)
	return nil
}

func (r *Runtime) connect(method, containerID, network string, on bool) error {
	unlock, err := r.lock(method)
	defer unlock()
	if err != nil {
		return err
	}
	c, err := r.find(containerID)
	if err != nil {
		return err
	}
	c.Networks = slices.DeleteFunc(c.Networks, func(n string) bool { return n == network })
	if on {
		c.Networks = append(c.Networks, network)
	}
	return nil
}

func (r *Runtime) ConnectNetwork(_ context.Context, id, network string) error {
	return r.connect("ConnectNetwork", id, network, true)
}

func (r *Runtime) JoinNetwork(_ context.Context, id string, l runtime.NetworkLink, _ int) error {
	return r.connect("JoinNetwork", id, l.Network, true)
}

func (r *Runtime) DisconnectNetwork(_ context.Context, id, network string) error {
	return r.connect("DisconnectNetwork", id, network, false)
}

// Foreign puts a container, a volume, a network and an image on the server that
// somebody else made.
func (r *Runtime) Foreign(name string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.containers[name] = &runtime.ContainerDetails{Container: runtime.Container{
		ID: name, Name: name, Image: name + ":1", Status: runtime.StatusRunning, State: "running",
		Labels: map[string]string{}, Created: time.Now(),
	}, Networks: []string{name}}
	r.containers[name].Ports = []runtime.Port{{HostPort: 4711, ContainerPort: 80, Protocol: "tcp"}}
	r.volumes[name] = runtime.Volume{Name: name, Driver: "local", Labels: map[string]string{}}
	r.networks[name] = runtime.Network{ID: name, Name: name, Driver: "bridge", Labels: map[string]string{}}
	r.images[name+":1"] = image(name + ":1")
}
