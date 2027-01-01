package remote

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
)

// An answer has to fit into one message of 4 MiB, and JSON makes bytes a third
// longer.
const maxLogBytes = 2 << 20

type handler func(context.Context, runtime.Runtime, request) (any, error)

// contextHandlers need what the server holds between calls.
var contextHandlers = map[string]func(context.Context, *Server, request) error{
	methodUploadContext: func(_ context.Context, s *Server, r request) error {
		return s.add(r.ID, r.Offset, r.Data)
	},
	methodBuildUpload: func(ctx context.Context, s *Server, r request) error {
		return s.build(ctx, r.ID, r.Name, buildOptions(r))
	},
	methodDiscardUpload: func(_ context.Context, s *Server, r request) error {
		s.discard(r.ID)
		return nil
	},
}

func buildOptions(r request) runtime.BuildOptions {
	if r.Build == nil {
		return runtime.BuildOptions{}
	}
	return *r.Build
}

var handlers = map[string]handler{
	methodPing: func(ctx context.Context, rt runtime.Runtime, _ request) (any, error) {
		return nil, rt.Ping(ctx)
	},
	methodSystemInfo: func(ctx context.Context, rt runtime.Runtime, _ request) (any, error) {
		return rt.SystemInfo(ctx)
	},
	methodListContainers: func(ctx context.Context, rt runtime.Runtime, r request) (any, error) {
		return rt.ListContainers(ctx, r.All)
	},
	methodListAll: func(ctx context.Context, rt runtime.Runtime, _ request) (any, error) {
		return rt.ListAllContainers(ctx)
	},
	methodGetContainer: func(ctx context.Context, rt runtime.Runtime, r request) (any, error) {
		return rt.GetContainer(ctx, r.ID)
	},
	methodCreateContainer: func(ctx context.Context, rt runtime.Runtime, r request) (any, error) {
		if r.Spec == nil {
			return nil, fmt.Errorf("no spec")
		}
		return nil, rt.CreateContainer(ctx, *r.Spec)
	},
	methodPullImage: func(ctx context.Context, rt runtime.Runtime, r request) (any, error) {
		return nil, rt.PullImage(ctx, r.Name)
	},
	methodRefreshImage: func(ctx context.Context, rt runtime.Runtime, r request) (any, error) {
		return nil, rt.RefreshImage(ctx, r.Name)
	},
	methodStartContainer: func(ctx context.Context, rt runtime.Runtime, r request) (any, error) {
		return nil, rt.StartContainer(ctx, r.ID)
	},
	methodStopContainer: func(ctx context.Context, rt runtime.Runtime, r request) (any, error) {
		return nil, rt.StopContainer(ctx, r.ID, stopOptions(r))
	},
	methodRestartContainer: func(ctx context.Context, rt runtime.Runtime, r request) (any, error) {
		return nil, rt.RestartContainer(ctx, r.ID, stopOptions(r))
	},
	methodDeleteContainer: func(ctx context.Context, rt runtime.Runtime, r request) (any, error) {
		return nil, rt.DeleteContainer(ctx, r.ID, r.Force)
	},
	methodOutput: func(ctx context.Context, rt runtime.Runtime, r request) (any, error) {
		return rt.Output(ctx, r.ID, r.Cmd)
	},
	methodContainerLogs: containerLogs,
	methodContainerStats: func(ctx context.Context, rt runtime.Runtime, r request) (any, error) {
		return rt.ContainerStats(ctx, r.ID)
	},
	methodBuildImage: func(ctx context.Context, rt runtime.Runtime, r request) (any, error) {
		return nil, rt.BuildImage(ctx, r.Name, r.Dockerfile, buildOptions(r))
	},
	methodInspectImage: func(ctx context.Context, rt runtime.Runtime, r request) (any, error) {
		return rt.InspectImage(ctx, r.Name)
	},
	methodGetResources: func(ctx context.Context, rt runtime.Runtime, r request) (any, error) {
		return rt.GetResources(ctx, r.ID)
	},
	methodUpdateResources: func(ctx context.Context, rt runtime.Runtime, r request) (any, error) {
		if r.Resources == nil {
			return nil, fmt.Errorf("no resources")
		}
		return rt.UpdateResources(ctx, r.ID, *r.Resources)
	},
	methodListImages: func(ctx context.Context, rt runtime.Runtime, _ request) (any, error) {
		return rt.ListImages(ctx)
	},
	methodImageID: func(ctx context.Context, rt runtime.Runtime, r request) (any, error) {
		return rt.ImageID(ctx, r.Name)
	},
	methodDeleteImage: func(ctx context.Context, rt runtime.Runtime, r request) (any, error) {
		return nil, rt.DeleteImage(ctx, r.ID, r.Force)
	},
	methodPruneImages: func(ctx context.Context, rt runtime.Runtime, r request) (any, error) {
		return rt.PruneImages(ctx, r.Before)
	},
	methodListVolumes: func(ctx context.Context, rt runtime.Runtime, _ request) (any, error) {
		return rt.ListVolumes(ctx)
	},
	methodCreateVolume: func(ctx context.Context, rt runtime.Runtime, r request) (any, error) {
		return nil, rt.CreateVolume(ctx, r.Name)
	},
	methodDeleteVolume: func(ctx context.Context, rt runtime.Runtime, r request) (any, error) {
		return nil, rt.DeleteVolume(ctx, r.Name)
	},
	methodListNetworks: func(ctx context.Context, rt runtime.Runtime, _ request) (any, error) {
		return rt.ListNetworks(ctx)
	},
	methodGetNetwork: func(ctx context.Context, rt runtime.Runtime, r request) (any, error) {
		return rt.GetNetwork(ctx, r.ID)
	},
	methodCreateNetwork: func(ctx context.Context, rt runtime.Runtime, r request) (any, error) {
		return nil, rt.CreateNetwork(ctx, r.Name)
	},
	methodDeleteNetwork: func(ctx context.Context, rt runtime.Runtime, r request) (any, error) {
		return nil, rt.DeleteNetwork(ctx, r.ID)
	},
	methodConnectNetwork: func(ctx context.Context, rt runtime.Runtime, r request) (any, error) {
		return nil, rt.ConnectNetwork(ctx, r.ID, r.Network)
	},
	methodJoinNetwork: func(ctx context.Context, rt runtime.Runtime, r request) (any, error) {
		if r.Link == nil {
			return nil, fmt.Errorf("no link")
		}
		return nil, rt.JoinNetwork(ctx, r.ID, *r.Link, r.Priority)
	},
	methodDisconnect: func(ctx context.Context, rt runtime.Runtime, r request) (any, error) {
		return nil, rt.DisconnectNetwork(ctx, r.ID, r.Network)
	},
}

// Serve runs one call of a Client on the runtime of the worker.
func (s *Server) Serve(ctx context.Context, method string, args []byte) ([]byte, error) {
	handle, ok := handlers[method]
	stateful, held := contextHandlers[method]
	if !ok && !held {
		return nil, fmt.Errorf("%s: %w", method, ErrUnsupported)
	}
	var r request
	if err := json.Unmarshal(args, &r); err != nil {
		return nil, fmt.Errorf("decode %s: %w", method, err)
	}
	if held {
		return nil, stateful(ctx, s, r)
	}
	result, err := handle(ctx, s.rt, r)
	if err != nil {
		return nil, err
	}
	return json.Marshal(result)
}

func stopOptions(r request) runtime.StopOptions {
	if r.Stop == nil {
		return runtime.StopOptions{}
	}
	return *r.Stop
}

func containerLogs(ctx context.Context, rt runtime.Runtime, r request) (any, error) {
	if r.Logs == nil || r.Logs.Follow {
		return nil, fmt.Errorf("follow logs: %w", ErrUnsupported)
	}
	logs, err := rt.ContainerLogs(ctx, r.ID, *r.Logs)
	if err != nil {
		return nil, err
	}
	defer func() { _ = logs.Close() }()
	return newest(logs, maxLogBytes)
}

// newest keeps the end of the log, from the start of a line.
func newest(r io.Reader, limit int) ([]byte, error) {
	var kept []byte
	cut := false
	chunk := make([]byte, 32<<10)
	for {
		n, err := r.Read(chunk)
		kept = append(kept, chunk[:n]...)
		if len(kept) > limit {
			kept = append(kept[:0], kept[len(kept)-limit:]...)
			cut = true
		}
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
	}
	if cut {
		if i := bytes.IndexByte(kept, '\n'); i >= 0 {
			kept = kept[i+1:]
		}
	}
	return kept, nil
}
