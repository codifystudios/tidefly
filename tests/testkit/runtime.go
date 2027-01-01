// Package testkit starts a whole plane for tests: every route and job against a
// real Postgres, with a runtime that only keeps things in memory.
package testkit

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
)

var errMissing = errors.New("no such object")

// Runtime keeps containers, volumes, networks and images in memory.
type Runtime struct {
	mu         sync.Mutex
	containers map[string]*runtime.ContainerDetails
	specs      map[string]runtime.ContainerSpec
	volumes    map[string]runtime.Volume
	networks   map[string]runtime.Network
	images     map[string]runtime.Image
	// Fail makes the next calls of the method with this name fail.
	Fail map[string]error

	watchers []chan runtime.ContainerEvent
	restarts map[string]int
	logs     map[string][]byte
	limits   map[string]runtime.ResourceConfig
	// What the containers and the host report to use.
	stats runtime.Stats
	host  runtime.SystemInfo
}

// NewRuntime returns an empty runtime.
func NewRuntime() *Runtime {
	return &Runtime{
		containers: map[string]*runtime.ContainerDetails{},
		specs:      map[string]runtime.ContainerSpec{},
		volumes:    map[string]runtime.Volume{},
		networks:   map[string]runtime.Network{},
		images:     map[string]runtime.Image{},
		Fail:       map[string]error{},
		restarts:   map[string]int{},
		logs:       map[string][]byte{},
		limits:     map[string]runtime.ResourceConfig{},
	}
}

func (r *Runtime) lock(method string) (func(), error) {
	r.mu.Lock()
	return r.mu.Unlock, r.Fail[method]
}

func (r *Runtime) find(id string) (*runtime.ContainerDetails, error) {
	if c, ok := r.containers[id]; ok {
		return c, nil
	}
	return nil, errMissing
}

// SetFailure changes what a method fails with while the plane runs.
func (r *Runtime) SetFailure(method string, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.Fail[method] = err
}

// Spec returns what the container with the name was created from.
func (r *Runtime) Spec(name string) (runtime.ContainerSpec, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	s, ok := r.specs[name]
	return s, ok
}

// State returns what the container with the name is doing.
func (r *Runtime) State(name string) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	if c, ok := r.containers[name]; ok {
		return c.State
	}
	return ""
}

// Restarts returns how often the container was restarted.
func (r *Runtime) Restarts(name string) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.restarts[name]
}

// Names returns the containers there are, sorted.
func (r *Runtime) Names() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []string
	for _, c := range r.containers {
		out = append(out, c.Name)
	}
	slices.Sort(out)
	return out
}

func (r *Runtime) Type() runtime.RuntimeType { return runtime.RuntimeDocker }

func (r *Runtime) Ping(context.Context) error {
	unlock, err := r.lock("Ping")
	defer unlock()
	return err
}

func (r *Runtime) SystemInfo(context.Context) (runtime.SystemInfo, error) {
	unlock, err := r.lock("SystemInfo")
	defer unlock()
	info := r.host
	info.RuntimeType, info.Version, info.OS, info.Architecture = runtime.RuntimeDocker, "29.0.0", "linux", "amd64"
	info.ContainerCount, info.TotalMemory = len(r.containers), 8<<30
	info.MemTotalMB, info.DiskTotalMB = 8192, 100_000
	return info, err
}

func (r *Runtime) list(method string, internal bool) ([]runtime.Container, error) {
	unlock, err := r.lock(method)
	defer unlock()
	var out []runtime.Container
	for _, c := range r.containers {
		if internal || c.Labels[runtime.LabelInternal] != runtime.LabelTrue {
			item := c.Container
			item.Networks, item.Mounts, item.Ports = slices.Clone(c.Networks), c.Mounts, c.Ports
			out = append(out, item)
		}
	}
	slices.SortFunc(out, func(a, b runtime.Container) int { return strings.Compare(a.Name, b.Name) })
	return out, err
}

func (r *Runtime) ListContainers(_ context.Context, all bool) ([]runtime.Container, error) {
	list, err := r.list("ListContainers", false)
	if !all {
		list = slices.DeleteFunc(list, func(c runtime.Container) bool { return c.Status != runtime.StatusRunning })
	}
	return list, err
}

func (r *Runtime) ListAllContainers(context.Context) ([]runtime.Container, error) {
	return r.list("ListAllContainers", true)
}

func (r *Runtime) GetContainer(_ context.Context, id string) (*runtime.ContainerDetails, error) {
	unlock, err := r.lock("GetContainer")
	defer unlock()
	if err != nil {
		return nil, err
	}
	c, err := r.find(id)
	if err != nil {
		return nil, err
	}
	out := *c
	out.Networks = slices.Clone(c.Networks)
	return &out, nil
}

// CreateContainer starts the container, as the runtimes do. Its ID is its name.
func (r *Runtime) CreateContainer(_ context.Context, spec runtime.ContainerSpec) error {
	unlock, err := r.lock("CreateContainer")
	defer unlock()
	if err != nil {
		return err
	}
	if _, taken := r.containers[spec.Name]; taken {
		return runtime.ErrNameTaken
	}
	c := &runtime.ContainerDetails{Env: spec.Env, RestartPolicy: spec.Restart}
	c.ID, c.Name, c.Image, c.Labels, c.Created = spec.Name, spec.Name, spec.Image, spec.Labels, time.Now()
	c.Status, c.State = runtime.StatusRunning, "running"
	if spec.Healthcheck != nil {
		c.Health = "healthy"
	}
	for _, p := range spec.Ports {
		host, _ := strconv.ParseUint(p.HostPort, 10, 16)
		c.Ports = append(c.Ports, runtime.Port{
			HostPort: uint16(host), ContainerPort: uint16(p.ContainerPort), Protocol: p.Protocol,
		})
	}
	for _, v := range spec.Volumes {
		c.Mounts = append(c.Mounts, runtime.Mount{Volume: v.Name, Destination: v.Mount, RW: !v.ReadOnly})
		if _, ok := r.volumes[v.Name]; !ok {
			r.volumes[v.Name] = runtime.Volume{Name: v.Name, Driver: "local", CreatedAt: time.Now()}
		}
	}
	c.Container.Mounts = c.Mounts
	for _, n := range []string{spec.Network, linked(spec.Link), linked(spec.Expose)} {
		if n != "" {
			c.Networks = append(c.Networks, n)
		}
	}
	r.containers[spec.Name], r.specs[spec.Name] = c, spec
	// Creating pulls what is missing, as the runtimes do.
	if _, ok := r.images[spec.Image]; !ok {
		r.images[spec.Image] = image(spec.Image)
	}
	return nil
}

func linked(l *runtime.NetworkLink) string {
	if l == nil {
		return ""
	}
	return l.Network
}

func (r *Runtime) change(method, id string, status runtime.ContainerStatus) error {
	unlock, err := r.lock(method)
	defer unlock()
	if err != nil {
		return err
	}
	c, err := r.find(id)
	if err != nil {
		return err
	}
	c.Status, c.State = status, string(status)
	return nil
}

func (r *Runtime) StartContainer(_ context.Context, id string) error {
	return r.change("StartContainer", id, runtime.StatusRunning)
}

func (r *Runtime) StopContainer(_ context.Context, id string, _ runtime.StopOptions) error {
	return r.change("StopContainer", id, runtime.StatusExited)
}

func (r *Runtime) RestartContainer(_ context.Context, id string, _ runtime.StopOptions) error {
	r.mu.Lock()
	r.restarts[id]++
	r.mu.Unlock()
	return r.change("RestartContainer", id, runtime.StatusRunning)
}

func (r *Runtime) DeleteContainer(_ context.Context, id string, _ bool) error {
	unlock, err := r.lock("DeleteContainer")
	defer unlock()
	if err != nil {
		return err
	}
	if _, err := r.find(id); err != nil {
		return err
	}
	delete(r.containers, id)
	return nil
}

func (r *Runtime) ContainerLogs(_ context.Context, id string, _ runtime.LogOptions) (io.ReadCloser, error) {
	unlock, err := r.lock("ContainerLogs")
	defer unlock()
	if err != nil {
		return nil, err
	}
	if _, err := r.find(id); err != nil {
		return nil, err
	}
	out, ok := r.logs[id]
	if !ok {
		out = frame("ready to accept connections\n")
	}
	return io.NopCloser(bytes.NewReader(out)), nil
}

// frame puts the header the runtimes send before a line of stdout.
func frame(line string) []byte {
	head := binary.BigEndian.AppendUint32([]byte{1, 0, 0, 0}, uint32(len(line)))
	return append(head, line...)
}

func (r *Runtime) ContainerStats(_ context.Context, id string) (runtime.Stats, error) {
	unlock, err := r.lock("ContainerStats")
	defer unlock()
	if err != nil {
		return runtime.Stats{}, err
	}
	_, err = r.find(id)
	return r.stats, err
}

func (r *Runtime) GetResources(_ context.Context, id string) (*runtime.ResourceConfig, error) {
	unlock, err := r.lock("GetResources")
	defer unlock()
	if err != nil {
		return nil, err
	}
	if _, err := r.find(id); err != nil {
		return nil, err
	}
	limits := r.limits[id]
	return &limits, nil
}

func (r *Runtime) UpdateResources(
	_ context.Context, id string, want runtime.ResourceConfig,
) (*runtime.UpdateResult, error) {
	unlock, err := r.lock("UpdateResources")
	defer unlock()
	if err != nil {
		return nil, err
	}
	if _, err := r.find(id); err != nil {
		return nil, err
	}
	r.limits[id] = want
	return &runtime.UpdateResult{Applied: []string{"limits"}}, nil
}

func (r *Runtime) Output(context.Context, string, []string) ([]byte, error) {
	unlock, err := r.lock("Output")
	defer unlock()
	return nil, err
}
