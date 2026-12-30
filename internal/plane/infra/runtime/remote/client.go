package remote

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/google/uuid"
)

// Caller carries one call to a worker and its answer back.
type Caller interface {
	Call(ctx context.Context, method string, args []byte) ([]byte, error)
}

const (
	callTimeout = time.Minute
	// Pulls and builds take as long as the network and the Dockerfile do.
	slowTimeout = 15 * time.Minute
)

// Runtime is the runtime of one worker. Events and consoles stay with the
// worker.
type Runtime struct {
	caller Caller
	kind   runtime.RuntimeType
}

var _ runtime.Runtime = (*Runtime)(nil)

func New(caller Caller, kind runtime.RuntimeType) *Runtime {
	return &Runtime{caller: caller, kind: kind}
}

func (r *Runtime) Type() runtime.RuntimeType { return r.kind }

// call sends the request and reads the answer into out, unless that is nil.
func (r *Runtime) call(ctx context.Context, method string, in request, out any) error {
	timeout := callTimeout
	switch method {
	case methodCreateContainer, methodPullImage, methodRefreshImage, methodBuildImage, methodBuildUpload,
		methodDeleteImage, methodPruneImages:
		timeout = slowTimeout
	case methodStopContainer, methodRestartContainer:
		// The worker answers only after the grace period.
		if in.Stop != nil && in.Stop.Timeout != nil {
			timeout += time.Duration(*in.Stop.Timeout) * time.Second
		}
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	args, err := json.Marshal(in)
	if err != nil {
		return fmt.Errorf("encode %s: %w", method, err)
	}
	result, err := r.caller.Call(ctx, method, args)
	if err != nil {
		return fmt.Errorf("%s: %w", method, err)
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(result, out); err != nil {
		return fmt.Errorf("decode %s: %w", method, err)
	}
	return nil
}

func (r *Runtime) Ping(ctx context.Context) error {
	return r.call(ctx, methodPing, request{}, nil)
}

func (r *Runtime) SystemInfo(ctx context.Context) (info runtime.SystemInfo, err error) {
	err = r.call(ctx, methodSystemInfo, request{}, &info)
	return info, err
}

func (r *Runtime) ListContainers(ctx context.Context, all bool) (list []runtime.Container, err error) {
	err = r.call(ctx, methodListContainers, request{All: all}, &list)
	return list, err
}

func (r *Runtime) ListAllContainers(ctx context.Context) (list []runtime.Container, err error) {
	err = r.call(ctx, methodListAll, request{}, &list)
	return list, err
}

func (r *Runtime) GetContainer(ctx context.Context, id string) (*runtime.ContainerDetails, error) {
	var details runtime.ContainerDetails
	if err := r.call(ctx, methodGetContainer, request{ID: id}, &details); err != nil {
		return nil, err
	}
	return &details, nil
}

func (r *Runtime) CreateContainer(ctx context.Context, spec runtime.ContainerSpec) error {
	return r.call(ctx, methodCreateContainer, request{Spec: &spec}, nil)
}

func (r *Runtime) PullImage(ctx context.Context, ref string) error {
	return r.call(ctx, methodPullImage, request{Name: ref}, nil)
}

func (r *Runtime) RefreshImage(ctx context.Context, ref string) error {
	return r.call(ctx, methodRefreshImage, request{Name: ref}, nil)
}

func (r *Runtime) StartContainer(ctx context.Context, id string) error {
	return r.call(ctx, methodStartContainer, request{ID: id}, nil)
}

func (r *Runtime) StopContainer(ctx context.Context, id string, opts runtime.StopOptions) error {
	return r.call(ctx, methodStopContainer, request{ID: id, Stop: &opts}, nil)
}

func (r *Runtime) RestartContainer(ctx context.Context, id string, opts runtime.StopOptions) error {
	return r.call(ctx, methodRestartContainer, request{ID: id, Stop: &opts}, nil)
}

func (r *Runtime) DeleteContainer(ctx context.Context, id string, force bool) error {
	return r.call(ctx, methodDeleteContainer, request{ID: id, Force: force}, nil)
}

// ContainerLogs returns the lines that are there, following is not possible.
func (r *Runtime) ContainerLogs(ctx context.Context, id string, opts runtime.LogOptions) (io.ReadCloser, error) {
	if opts.Follow {
		return nil, fmt.Errorf("follow logs: %w", ErrUnsupported)
	}
	var data []byte
	if err := r.call(ctx, methodContainerLogs, request{ID: id, Logs: &opts}, &data); err != nil {
		return nil, err
	}
	return io.NopCloser(bytes.NewReader(data)), nil
}

func (r *Runtime) ContainerStats(ctx context.Context, id string) (stats runtime.Stats, err error) {
	err = r.call(ctx, methodContainerStats, request{ID: id}, &stats)
	return stats, err
}

func (r *Runtime) BuildImage(ctx context.Context, tag, dockerfile string, opts runtime.BuildOptions) error {
	return r.call(ctx, methodBuildImage, request{Name: tag, Dockerfile: dockerfile, Build: &opts}, nil)
}

// BuildImageFromContext sends the context to the worker piece by piece and
// builds it there.
func (r *Runtime) BuildImageFromContext(
	ctx context.Context, tag string, opts runtime.BuildOptions, buildContext io.Reader,
) (err error) {
	id := uuid.NewString()
	defer func() {
		if err != nil {
			// The worker may still hold what was sent.
			_ = r.call(context.WithoutCancel(ctx), methodDiscardUpload, request{ID: id}, nil)
		}
	}()
	if err := r.upload(ctx, id, buildContext); err != nil {
		return err
	}
	return r.call(ctx, methodBuildUpload, request{ID: id, Name: tag, Build: &opts}, nil)
}

// upload sends one chunk after the other, the worker takes them only in order.
func (r *Runtime) upload(ctx context.Context, id string, buildContext io.Reader) error {
	chunk := make([]byte, chunkBytes)
	var offset int64
	for {
		n, readErr := io.ReadFull(buildContext, chunk)
		if n > 0 {
			err := r.call(ctx, methodUploadContext, request{ID: id, Offset: offset, Data: chunk[:n]}, nil)
			if offset == 0 && errors.Is(err, ErrUnsupported) {
				return fmt.Errorf("the agent of this worker is too old to build from a repository: %w", err)
			}
			if err != nil {
				return err
			}
			offset += int64(n)
		}
		if errors.Is(readErr, io.EOF) || errors.Is(readErr, io.ErrUnexpectedEOF) {
			return nil
		}
		if readErr != nil {
			return fmt.Errorf("read build context: %w", readErr)
		}
	}
}

func (r *Runtime) InspectImage(ctx context.Context, tag string) (*runtime.ImageInspect, error) {
	var inspect runtime.ImageInspect
	if err := r.call(ctx, methodInspectImage, request{Name: tag}, &inspect); err != nil {
		return nil, err
	}
	return &inspect, nil
}

func (r *Runtime) GetResources(ctx context.Context, containerID string) (*runtime.ResourceConfig, error) {
	var cfg runtime.ResourceConfig
	if err := r.call(ctx, methodGetResources, request{ID: containerID}, &cfg); err != nil {
		return nil, err
	}
	return &cfg, nil
}

func (r *Runtime) UpdateResources(
	ctx context.Context, containerID string, cfg runtime.ResourceConfig,
) (*runtime.UpdateResult, error) {
	var result runtime.UpdateResult
	if err := r.call(ctx, methodUpdateResources, request{ID: containerID, Resources: &cfg}, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

func (r *Runtime) ExecAttach(context.Context, string, runtime.ExecConn) error {
	return fmt.Errorf("console: %w", ErrUnsupported)
}

func (r *Runtime) ListImages(ctx context.Context) (list []runtime.Image, err error) {
	err = r.call(ctx, methodListImages, request{}, &list)
	return list, err
}

func (r *Runtime) PruneImages(ctx context.Context, before time.Time) (removed int, err error) {
	err = r.call(ctx, methodPruneImages, request{Before: before}, &removed)
	return removed, err
}

func (r *Runtime) ImageID(ctx context.Context, ref string) (id string, err error) {
	err = r.call(ctx, methodImageID, request{Name: ref}, &id)
	return id, err
}

func (r *Runtime) DeleteImage(ctx context.Context, id string, force bool) error {
	return r.call(ctx, methodDeleteImage, request{ID: id, Force: force}, nil)
}

func (r *Runtime) ListVolumes(ctx context.Context) (list []runtime.Volume, err error) {
	err = r.call(ctx, methodListVolumes, request{}, &list)
	return list, err
}

func (r *Runtime) CreateVolume(ctx context.Context, name string) error {
	return r.call(ctx, methodCreateVolume, request{Name: name}, nil)
}

func (r *Runtime) DeleteVolume(ctx context.Context, name string) error {
	return r.call(ctx, methodDeleteVolume, request{Name: name}, nil)
}

func (r *Runtime) ListNetworks(ctx context.Context) (list []runtime.Network, err error) {
	err = r.call(ctx, methodListNetworks, request{}, &list)
	return list, err
}

func (r *Runtime) GetNetwork(ctx context.Context, id string) (*runtime.Network, error) {
	var network runtime.Network
	if err := r.call(ctx, methodGetNetwork, request{ID: id}, &network); err != nil {
		return nil, err
	}
	return &network, nil
}

func (r *Runtime) CreateNetwork(ctx context.Context, name string) error {
	return r.call(ctx, methodCreateNetwork, request{Name: name}, nil)
}

func (r *Runtime) DeleteNetwork(ctx context.Context, id string) error {
	return r.call(ctx, methodDeleteNetwork, request{ID: id}, nil)
}

func (r *Runtime) ConnectNetwork(ctx context.Context, containerID, networkName string) error {
	return r.call(ctx, methodConnectNetwork, request{ID: containerID, Network: networkName}, nil)
}

func (r *Runtime) JoinNetwork(ctx context.Context, containerID string, l runtime.NetworkLink, priority int) error {
	return r.call(ctx, methodJoinNetwork, request{ID: containerID, Link: &l, Priority: priority}, nil)
}

func (r *Runtime) DisconnectNetwork(ctx context.Context, containerID, networkName string) error {
	return r.call(ctx, methodDisconnect, request{ID: containerID, Network: networkName}, nil)
}

// EventStream reports that there is none.
func (r *Runtime) EventStream(context.Context) (<-chan runtime.ContainerEvent, <-chan error) {
	events := make(chan runtime.ContainerEvent)
	errs := make(chan error, 1)
	errs <- fmt.Errorf("events: %w", ErrUnsupported)
	close(events)
	return events, errs
}
