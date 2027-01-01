// Package remote runs the runtime of a worker from the plane. Client is the
// half on the plane, Serve the half on the worker.
package remote

import (
	"errors"
	"time"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
)

// ErrUnsupported marks what a worker cannot do for the plane.
var ErrUnsupported = errors.New("not supported on a worker yet")

// request holds the arguments of any method.
type request struct {
	ID         string                  `json:"id,omitempty"`
	Name       string                  `json:"name,omitempty"`
	Network    string                  `json:"network,omitempty"`
	Dockerfile string                  `json:"dockerfile,omitempty"`
	Build      *runtime.BuildOptions   `json:"build,omitempty"`
	All        bool                    `json:"all,omitempty"`
	Force      bool                    `json:"force,omitempty"`
	Before     time.Time               `json:"before,omitzero"`
	Offset     int64                   `json:"offset,omitempty"`
	Data       []byte                  `json:"data,omitempty"`
	Priority   int                     `json:"priority,omitempty"`
	Spec       *runtime.ContainerSpec  `json:"spec,omitempty"`
	Link       *runtime.NetworkLink    `json:"link,omitempty"`
	Stop       *runtime.StopOptions    `json:"stop,omitempty"`
	Logs       *runtime.LogOptions     `json:"logs,omitempty"`
	Resources  *runtime.ResourceConfig `json:"resources,omitempty"`
	Cmd        []string                `json:"cmd,omitempty"`
}

const (
	// MethodCancel gives up the call whose command ID is its argument. The
	// worker handles it itself.
	MethodCancel = "Cancel"

	methodPing             = "Ping"
	methodSystemInfo       = "SystemInfo"
	methodListContainers   = "ListContainers"
	methodListAll          = "ListAllContainers"
	methodGetContainer     = "GetContainer"
	methodCreateContainer  = "CreateContainer"
	methodPullImage        = "PullImage"
	methodRefreshImage     = "RefreshImage"
	methodStartContainer   = "StartContainer"
	methodStopContainer    = "StopContainer"
	methodRestartContainer = "RestartContainer"
	methodDeleteContainer  = "DeleteContainer"
	methodContainerLogs    = "ContainerLogs"
	methodContainerStats   = "ContainerStats"
	methodBuildImage       = "BuildImage"
	methodUploadContext    = "UploadContext"
	methodBuildUpload      = "BuildUpload"
	methodDiscardUpload    = "DiscardUpload"
	methodInspectImage     = "InspectImage"
	methodGetResources     = "GetResources"
	methodUpdateResources  = "UpdateResources"
	methodListImages       = "ListImages"
	methodDeleteImage      = "DeleteImage"
	methodImageID          = "ImageID"
	methodPruneImages      = "PruneImages"
	methodListVolumes      = "ListVolumes"
	methodCreateVolume     = "CreateVolume"
	methodDeleteVolume     = "DeleteVolume"
	methodListNetworks     = "ListNetworks"
	methodGetNetwork       = "GetNetwork"
	methodCreateNetwork    = "CreateNetwork"
	methodDeleteNetwork    = "DeleteNetwork"
	methodConnectNetwork   = "ConnectNetwork"
	methodJoinNetwork      = "JoinNetwork"
	methodDisconnect       = "DisconnectNetwork"
	methodOutput           = "Output"
)

// known maps the errors that callers tell apart to their names on the wire.
var known = map[string]error{
	"name_taken":  runtime.ErrNameTaken,
	"unsupported": ErrUnsupported,
}

// Kind names the known error that err is, if any.
func Kind(err error) string {
	for kind, target := range known {
		if errors.Is(err, target) {
			return kind
		}
	}
	return ""
}

// Error is a failure the worker reported.
type Error struct {
	Message string
	Kind    string
}

func (e *Error) Error() string { return "worker: " + e.Message }

func (e *Error) Unwrap() error { return known[e.Kind] }
