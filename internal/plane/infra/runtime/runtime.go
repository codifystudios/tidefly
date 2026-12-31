// Package runtime defines the container runtime abstraction and types used across Tidefly.
package runtime

import (
	"context"
	"io"
	"strings"
	"sync/atomic"
	"time"
)

// MaxContextBytes limits a build context, the plane holds it in memory.
const MaxContextBytes = 256 << 20

type RuntimeType string

const (
	RuntimeDocker RuntimeType = "docker"
	RuntimePodman RuntimeType = "podman"
)

type ContainerStatus string

const (
	StatusRunning    ContainerStatus = "running"
	StatusStopped    ContainerStatus = "stopped"
	StatusPaused     ContainerStatus = "paused"
	StatusExited     ContainerStatus = "exited"
	StatusDead       ContainerStatus = "dead"
	StatusRestarting ContainerStatus = "restarting"
	StatusCreated    ContainerStatus = "created"
	StatusUnknown    ContainerStatus = "unknown"
)

type Container struct {
	ID       string            `json:"id"`
	Name     string            `json:"name"`
	Image    string            `json:"image"`
	Status   ContainerStatus   `json:"status" enum:"running,stopped,paused,exited,dead,restarting,created,unknown"`
	State    string            `json:"state"`
	Created  time.Time         `json:"created"`
	Ports    []Port            `json:"ports"`
	Labels   map[string]string `json:"labels,omitempty"`
	Mounts   []Mount           `json:"mounts,omitempty"`
	Networks []string          `json:"networks,omitempty"`
	// WorkerID and WorkerName say which server the plane found it on, both are
	// empty for the plane itself.
	WorkerID   string `json:"worker_id,omitempty"`
	WorkerName string `json:"worker_name,omitempty"`
}

type ContainerDetails struct {
	Container
	Command       string   `json:"command"`
	Entrypoint    []string `json:"entrypoint"`
	Env           []string `json:"env"`
	Mounts        []Mount  `json:"mounts"`
	Networks      []string `json:"networks"`
	RestartPolicy string   `json:"restart_policy"`
	// Health is what the healthcheck says, empty without one.
	Health   string `json:"health,omitempty"`
	ExitCode int    `json:"exit_code"`
	// Restarts counts how often the restart policy started the container again.
	Restarts int `json:"restarts,omitempty"`
}

// BuildOptions is what a build takes besides its files.
type BuildOptions struct {
	// Dockerfile is its path in the build context, "Dockerfile" if empty.
	Dockerfile string `json:"dockerfile,omitempty"`
	// Target is the stage of a multi-stage build to stop at.
	Target string `json:"target,omitempty"`
	// Args fill the ARG lines. They stay visible in the history of the image.
	Args map[string]string `json:"args,omitempty"`
}

// ContainerSpec describes a container to be created via Deploy.
type ContainerSpec struct {
	Name        string
	Image       string
	Env         []string
	Ports       []PortBinding
	Volumes     []VolumeMount
	Labels      map[string]string
	Healthcheck *Healthcheck
	Restart     string
	// MaxRestarts limits an on-failure policy, 0 for no limit.
	MaxRestarts int
	Command     string
	// Args replaces the image's command without a shell. It wins over Command.
	Args    []string
	Network string
	// Link joins a second network where peers find the container by an alias.
	Link *NetworkLink
	// Alias is a second name of the container on Network.
	Alias string
	// Expose joins the proxy network as well.
	Expose    *NetworkLink
	Resources Resources
}

// Resources bounds what a container may use. Zero means no bound.
type Resources struct {
	Memory int64 // hard limit in bytes
	CPUs   float64
	// What the container is promised when the host runs short.
	MemoryReservation int64
	CPUShares         int64
}

// NetworkLink is a network and the name of the container on it.
type NetworkLink struct {
	Network string `json:"network"`
	Alias   string `json:"alias"`
}

type PortBinding struct {
	HostPort      string // e.g. "5432"
	ContainerPort int
	Protocol      string // "tcp" | "udp"
	// Loopback publishes on 127.0.0.1 only, so that nothing outside the host
	// reaches the port.
	Loopback bool
	// IPv6 publishes on the IPv6 addresses of the host too, where Docker binds
	// IPv4 only. Podman does both anyway.
	IPv6 bool
}

type VolumeMount struct {
	Name     string // volume name
	Mount    string // container path
	ReadOnly bool
}

type Healthcheck struct {
	Test        []string
	Interval    time.Duration
	Timeout     time.Duration
	Retries     int
	StartPeriod time.Duration
}

type Port struct {
	HostIP        string `json:"host_ip"`
	HostPort      uint16 `json:"host_port"`
	ContainerPort uint16 `json:"container_port"`
	Protocol      string `json:"protocol"`
}

type Mount struct {
	// Volume is the name of the mounted volume, empty for other mounts. Source
	// is a path on the host for those of a single container.
	Volume      string `json:"volume,omitempty"`
	Source      string `json:"source"`
	Destination string `json:"destination"`
	Mode        string `json:"mode"`
	RW          bool   `json:"rw"`
}

type Image struct {
	ID      string    `json:"id"`
	Tags    []string  `json:"tags"`
	Size    int64     `json:"size"`
	Created time.Time `json:"created"`
}

type ImageInspect struct {
	Cmd        []string
	Entrypoint []string
}

type Volume struct {
	Name      string            `json:"name"`
	Driver    string            `json:"driver"`
	Mountpath string            `json:"mountpath"`
	Labels    map[string]string `json:"labels,omitempty"`
	CreatedAt time.Time         `json:"created_at"`
}

type Network struct {
	ID     string            `json:"id"`
	Name   string            `json:"name"`
	Driver string            `json:"driver"`
	Scope  string            `json:"scope"`
	IPAM   []NetworkSubnet   `json:"ipam,omitempty"`
	Labels map[string]string `json:"labels,omitempty"`
}

type NetworkSubnet struct {
	Subnet  string `json:"subnet"`
	Gateway string `json:"gateway"`
}

type SystemInfo struct {
	RuntimeType    RuntimeType `json:"runtime_type"`
	Version        string      `json:"version"`
	APIVersion     string      `json:"api_version"`
	OS             string      `json:"os"`
	Architecture   string      `json:"architecture"`
	TotalMemory    int64       `json:"total_memory"`
	ContainerCount int         `json:"container_count"`
	RunningCount   int         `json:"running_count"`
	PausedCount    int         `json:"paused_count"`
	StoppedCount   int         `json:"stopped_count"`
	CPUPercent     float64     `json:"cpu_percent"`
	MemUsedMB      int64       `json:"mem_used_mb"`
	MemTotalMB     int64       `json:"mem_total_mb"`
	MemPercent     float64     `json:"mem_percent"`
	DiskUsedMB     int64       `json:"disk_used_mb"`
	DiskTotalMB    int64       `json:"disk_total_mb"`
	DiskPercent    float64     `json:"disk_percent"`
	UptimeSeconds  uint64      `json:"uptime_seconds"`
	// Limits the runtime accepts and does not enforce.
	MissingLimits []string `json:"missing_limits,omitempty"`
	Rootless      bool     `json:"rootless,omitempty"`
}

type StopOptions struct {
	Timeout *int
}

type LogOptions struct {
	Follow     bool
	Tail       string
	Since      string
	Timestamps bool
}

type Runtime interface {
	Type() RuntimeType
	Ping(ctx context.Context) error
	SystemInfo(ctx context.Context) (SystemInfo, error)

	ListContainers(ctx context.Context, all bool) ([]Container, error)

	ListAllContainers(ctx context.Context) ([]Container, error)
	GetContainer(ctx context.Context, id string) (*ContainerDetails, error)
	CreateContainer(ctx context.Context, spec ContainerSpec) error
	// PullImage fetches the image unless it is there already.
	PullImage(ctx context.Context, ref string) error
	// RefreshImage asks the registry even if the image is there.
	RefreshImage(ctx context.Context, ref string) error
	StartContainer(ctx context.Context, id string) error
	StopContainer(ctx context.Context, id string, opts StopOptions) error
	RestartContainer(ctx context.Context, id string, opts StopOptions) error
	DeleteContainer(ctx context.Context, id string, force bool) error
	ContainerLogs(ctx context.Context, id string, opts LogOptions) (io.ReadCloser, error)
	// ContainerStats fails for a container that is not running.
	ContainerStats(ctx context.Context, id string) (Stats, error)
	// BuildImage returns once the image is built.
	BuildImage(ctx context.Context, tag, dockerfile string, opts BuildOptions) error
	BuildImageFromContext(ctx context.Context, tag string, opts BuildOptions, buildContext io.Reader) error
	InspectImage(ctx context.Context, tag string) (*ImageInspect, error)

	GetResources(ctx context.Context, containerID string) (*ResourceConfig, error)
	UpdateResources(ctx context.Context, containerID string, cfg ResourceConfig) (*UpdateResult, error)

	ExecAttach(ctx context.Context, containerID string, ws ExecConn) error

	// ImageID returns the ID of an image, empty when it is not there.
	ImageID(ctx context.Context, ref string) (string, error)
	ListImages(ctx context.Context) ([]Image, error)
	DeleteImage(ctx context.Context, id string, force bool) error
	// PruneImages removes images without a tag that no container uses and that
	// are older than before. ListImages does not show these.
	PruneImages(ctx context.Context, before time.Time) (int, error)

	ListVolumes(ctx context.Context) ([]Volume, error)
	CreateVolume(ctx context.Context, name string) error
	DeleteVolume(ctx context.Context, name string) error

	ListNetworks(ctx context.Context) ([]Network, error)
	GetNetwork(ctx context.Context, id string) (*Network, error)
	CreateNetwork(ctx context.Context, name string) error
	DeleteNetwork(ctx context.Context, id string) error
	ConnectNetwork(ctx context.Context, containerID, networkName string) error
	// JoinNetwork connects a container under an alias, creating the network first.
	JoinNetwork(ctx context.Context, containerID string, l NetworkLink, priority int) error
	DisconnectNetwork(ctx context.Context, containerID, networkName string) error

	EventStream(ctx context.Context) (<-chan ContainerEvent, <-chan error)
}

// Commander runs a command in a container and returns what it prints. It is
// separate from Runtime: workers cannot do it yet.
type Commander interface {
	// Output fails if the command does not exit with 0.
	Output(ctx context.Context, containerID string, cmd []string) ([]byte, error)
}

// NeedsRestart returns true if a container in this state should be
// restarted by the self-healing job.
func NeedsRestart(s ContainerStatus) bool {
	switch s {
	case StatusExited, StatusDead, StatusStopped:
		return true
	default:
		return false
	}
}

//nolint:whitespace
func MapStatus(state string) ContainerStatus {
	switch strings.ToLower(state) {
	case "running":
		return StatusRunning
	case "exited":
		return StatusExited
	case "dead":
		return StatusDead
	case "stopped":
		return StatusStopped
	case "restarting":
		return StatusRestarting
	case "paused":
		return StatusPaused
	case "created", "configured":
		return StatusCreated
	default:
		return StatusUnknown
	}
}

// Rootless reports whether the runtime runs without root. It asks until it got
// an answer and counts no answer as yes, which is the careful one.
func Rootless(rt Runtime) func(context.Context) bool {
	var answer atomic.Pointer[bool]
	return func(ctx context.Context) bool {
		if known := answer.Load(); known != nil {
			return *known
		}
		info, err := rt.SystemInfo(ctx)
		if err != nil {
			return true
		}
		answer.Store(&info.Rootless)
		return info.Rootless
	}
}
