package runtime_test

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime/docker"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime/podman"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime/remote"
	agentpb "github.com/codifystudios/tidefly/internal/proto"
)

// The contract holds for every runtime. It needs a real one:
//
//	TEST_RUNTIME=podman go test ./tests/plane/runtime -run Contract
//
// TEST_RUNTIME_SOCKET overrides the socket.
func open(t *testing.T) runtime.Runtime {
	t.Helper()
	socket := os.Getenv("TEST_RUNTIME_SOCKET")
	var (
		rt  runtime.Runtime
		err error
	)
	switch os.Getenv("TEST_RUNTIME") {
	case "docker":
		rt, err = docker.New(socket, nil)
	case "podman":
		rt, err = podman.New(socket, nil)
	default:
		t.Skip("TEST_RUNTIME is not set")
	}
	if err != nil {
		t.Fatal(err)
	}
	if overWorker() {
		return remote.New(newLoopback(rt), rt.Type())
	}
	return rt
}

// overWorker runs the contract through what a plane sends to a worker.
func overWorker() bool { return os.Getenv("TEST_RUNTIME_REMOTE") != "" }

// messageLimit is what one gRPC message takes, less its envelope.
const messageLimit = 4<<20 - 1<<10

type loopback struct{ server *remote.Server }

func newLoopback(rt runtime.Runtime) loopback { return loopback{remote.NewServer(rt)} }

func (l loopback) Call(ctx context.Context, method string, args []byte) ([]byte, error) {
	result, err := l.server.Serve(ctx, method, args)
	if err != nil {
		return nil, &remote.Error{Message: err.Error(), Kind: remote.Kind(err)}
	}
	if len(args) > messageLimit || len(result) > messageLimit {
		return nil, fmt.Errorf("%s does not fit into a message", method)
	}
	return result, nil
}

// Open joins two ends of a stream, as the tunnel does.
func (l loopback) Open(ctx context.Context, method string, args []byte) (*remote.Stream, error) {
	var plane, worker *remote.Stream
	plane = remote.NewStream("vt", func(f *agentpb.StreamFrame) error { worker.Deliver(f); return nil })
	worker = remote.NewStream("vt", func(f *agentpb.StreamFrame) error {
		if len(f.Data) > messageLimit {
			return fmt.Errorf("%s does not fit into a message", method)
		}
		plane.Deliver(f)
		return nil
	})
	if err := plane.Ready(); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	go func() {
		<-worker.Done()
		cancel()
	}()
	go func() {
		err := worker.Ready()
		if err == nil {
			err = l.server.ServeStream(ctx, method, args, worker)
		}
		worker.Close(err)
	}()
	return plane, nil
}

const (
	image   = "docker.io/library/alpine:3"
	network = "vt-contract"
	second  = "vt-contract-second"
)

// limited reports whether the runtime can enforce limits, which takes delegated
// cgroups. TEST_RUNTIME_NO_LIMITS says that it cannot.
func limited() bool { return os.Getenv("TEST_RUNTIME_NO_LIMITS") == "" }

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(30 * time.Second); !ok(); time.Sleep(200 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("timed out: %s", what)
		}
	}
}

const service = "vt-contract-svc"

// collect gathers the events of the containers of this test.
func collect(ctx context.Context, rt runtime.Runtime) <-chan runtime.ContainerEvent {
	events, errs := rt.EventStream(ctx)
	seen := make(chan runtime.ContainerEvent, 256)
	go func() {
		for {
			select {
			case e, ok := <-events:
				if !ok {
					return
				}
				if strings.HasPrefix(e.Name, "vt-contract") {
					seen <- e
				}
			case <-errs: //nolint:errcheck // the missing events fail the test
				return
			}
		}
	}()
	time.Sleep(time.Second) // the stream has no signal that it is up
	return seen
}

func TestContract(t *testing.T) {
	rt := open(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	if err := rt.Ping(ctx); err != nil {
		t.Fatal(err)
	}
	info, err := rt.SystemInfo(ctx)
	if err != nil || info.Version == "" {
		t.Errorf("system info: %+v, %v", info, err)
	}
	var missing []string
	if !limited() {
		missing = []string{runtime.LimitMemory, runtime.LimitCPU}
	}
	if !slices.Equal(info.MissingLimits, missing) {
		t.Errorf("missing limits: %v, want %v", info.MissingLimits, missing)
	}
	for range 2 { // an existing network is not an error
		if err := rt.CreateNetwork(ctx, network); err != nil && rt.Type() == runtime.RuntimePodman {
			t.Fatal(err)
		}
	}
	remove := func() {
		for _, name := range []string{service, "vt-contract-exit", "vt-contract-peer", "vt-contract-oom", "vt-contract-held", "vt-contract-late",
			"vt-contract-host", "vt-contract-near", "vt-contract-far"} {
			_ = rt.DeleteContainer(context.WithoutCancel(ctx), name, true)
		}
		_ = rt.DeleteNetwork(context.WithoutCancel(ctx), network)
		_ = rt.DeleteNetwork(context.WithoutCancel(ctx), second)
		_ = rt.DeleteVolume(context.WithoutCancel(ctx), "vt-contract-data")
		_ = rt.DeleteImage(context.WithoutCancel(ctx), "localhost/vt-contract:latest", true)
	}
	remove()
	t.Cleanup(remove)
	if err := rt.CreateNetwork(ctx, network); err != nil {
		t.Fatal(err)
	}
	if err := rt.CreateVolume(ctx, "vt-contract-data"); err != nil {
		t.Fatal(err)
	}
	checkPortTaken(ctx, t, rt)

	seen := collect(ctx, rt)

	spec := runtime.ContainerSpec{
		Name:    service,
		Image:   image,
		Env:     []string{"VT=a=b"},
		Args:    []string{"sh", "-c", "echo out-line; echo err-line >&2; sleep 600"},
		Labels:  map[string]string{runtime.LabelServiceID: "vt-1", "vt": "yes"},
		Network: network,
		Alias:   "vt-alias",
		Volumes: []runtime.VolumeMount{{Name: "vt-contract-data", Mount: "/data"}},
		Healthcheck: &runtime.Healthcheck{
			Test: []string{"CMD-SHELL", "true"}, Interval: time.Second, Timeout: 3 * time.Second, Retries: 3,
		},
		Resources: runtime.Resources{Memory: 64 << 20, CPUs: 0.5},
	}
	if err := rt.CreateContainer(ctx, spec); err != nil {
		t.Fatal(err)
	}

	checkRunning(ctx, t, rt)
	checkLists(ctx, t, rt)
	checkUpdate(ctx, t, rt)
	checkNetworks(ctx, t, rt)
	peer := checkPeer(ctx, t, rt)
	taken := spec
	taken.Labels = map[string]string{runtime.LabelServiceID: "vt-2"}
	if err := rt.CreateContainer(ctx, taken); !errors.Is(err, runtime.ErrNameTaken) {
		t.Errorf("foreign name: %v", err)
	}
	nowhere := runtime.ContainerSpec{Name: "vt-contract-nowhere", Image: "localhost/vt-no-registry:latest", Network: network}
	if err := rt.CreateContainer(ctx, nowhere); err == nil {
		t.Error("an image that is nowhere starts")
	}
	crash := checkLifecycle(ctx, t, rt)
	checkEvents(t, seen, peer, crash)
	checkIsolation(ctx, t, rt)
	checkOOM(ctx, t, rt, seen)
	checkBuild(ctx, t, rt)
}

func checkRunning(ctx context.Context, t *testing.T, rt runtime.Runtime) {
	t.Helper()
	var (
		d   *runtime.ContainerDetails
		err error
	)
	eventually(t, "healthy", func() bool {
		d, err = rt.GetContainer(ctx, service)
		return err == nil && d.Health == "healthy"
	})
	checkDetails(ctx, t, rt, d)
	checkUse(ctx, t, rt)
	checkCommands(ctx, t, rt)
	checkHangup(ctx, t, rt)
	checkFollow(ctx, t, rt)
}

func checkDetails(ctx context.Context, t *testing.T, rt runtime.Runtime, d *runtime.ContainerDetails) {
	t.Helper()
	if d.Name != service || d.Status != runtime.StatusRunning || d.Labels["vt"] != "yes" ||
		!slices.Contains(d.Env, "VT=a=b") || !slices.Contains(d.Networks, network) || d.RestartPolicy != "unless-stopped" {
		t.Errorf("details: %+v", d)
	}
	if len(d.Mounts) != 1 || d.Mounts[0].Volume != "vt-contract-data" || d.Mounts[0].Destination != "/data" {
		t.Errorf("mounts: %+v", d.Mounts)
	}
	for _, all := range []bool{false, true} {
		list, err := rt.ListContainers(ctx, all)
		i := slices.IndexFunc(list, func(c runtime.Container) bool { return c.Name == service })
		if err != nil || i < 0 || list[i].ID != d.ID || list[i].Status != runtime.StatusRunning {
			t.Errorf("list all=%v: %v", all, err)
		}
	}
}

func checkUse(ctx context.Context, t *testing.T, rt runtime.Runtime) {
	t.Helper()
	limits, err := rt.GetResources(ctx, service)
	if limited() && (err != nil || limits.MemoryMB != 64 || limits.CPUCores != 0.5) {
		t.Errorf("limits: %+v, %v", limits, err)
	}
	stats, err := rt.ContainerStats(ctx, service)
	if err != nil || stats.PIDs == 0 || (limited() && (stats.MemUsage == 0 || stats.MemLimit != 64<<20)) {
		t.Errorf("stats: %+v, %v", stats, err)
	}
	logs, err := rt.ContainerLogs(ctx, service, runtime.LogOptions{Tail: "10"})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(logs)
	_ = logs.Close()
	// Every consumer reads the multiplexed form: 8 bytes of header per line.
	if len(raw) < 8 || (raw[0] != 1 && raw[0] != 2) || !strings.Contains(string(raw), "out-line") ||
		!strings.Contains(string(raw), "err-line") {
		t.Errorf("logs: %q", raw)
	}
}

// checkFollow reads the log of a running container and gives it up again.
func checkFollow(ctx context.Context, t *testing.T, rt runtime.Runtime) {
	t.Helper()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	logs, err := rt.ContainerLogs(ctx, service, runtime.LogOptions{Follow: true, Tail: "10"})
	if err != nil {
		t.Fatal(err)
	}
	seen := make(chan []byte)
	go func() {
		var raw []byte
		buf := make([]byte, 64)
		for !bytes.Contains(raw, []byte("out-line")) || !bytes.Contains(raw, []byte("err-line")) {
			n, err := logs.Read(buf)
			raw = append(raw, buf[:n]...)
			if err != nil {
				break
			}
		}
		seen <- raw
		// The container stays quiet: only giving up ends the read.
		_, _ = io.Copy(io.Discard, logs)
		close(seen)
	}()
	select {
	case raw := <-seen:
		if len(raw) < 8 || (raw[0] != 1 && raw[0] != 2) || !bytes.Contains(raw, []byte("err-line")) {
			t.Errorf("followed logs: %q", raw)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("followed logs: nothing came")
	}
	cancel()
	_ = logs.Close()
	select {
	case <-seen:
	case <-time.After(30 * time.Second):
		t.Error("followed logs: still reading after they were given up")
	}
}

// checkHangup closes a console without leaving its shell, as a browser tab does,
// and looks from a second one whether the shell is gone.
func checkHangup(ctx context.Context, t *testing.T, rt runtime.Runtime) {
	t.Helper()
	open := func() (func(string), *console, chan error) {
		ws := &console{in: make(chan []byte, 8)}
		done := make(chan error, 1)
		go func() { done <- rt.ExecAttach(ctx, service, ws) }()
		eventually(t, "shell", func() bool { return strings.Contains(ws.output(), `"shell"`) })
		return func(line string) {
			raw, _ := json.Marshal(runtime.ExecMessage{Type: "input", Data: line + "\n"})
			ws.in <- raw
		}, ws, done
	}
	// A program that runs in the shell must not keep it alive.
	send, ws, done := open()
	send("echo $$ > /tmp/vt-shell; echo vt-$((50+1)); sleep 600")
	eventually(t, "first console", func() bool { return strings.Contains(ws.output(), "vt-51") })
	close(ws.in)
	if err := <-done; err != nil {
		t.Errorf("first console: %v", err)
	}

	send, ws, done = open()
	defer func() {
		close(ws.in)
		if err := <-done; err != nil {
			t.Errorf("second console: %v", err)
		}
	}()
	eventually(t, "the shell of a closed console is gone", func() bool {
		send("kill -0 $(cat /tmp/vt-shell) 2>/dev/null || echo vt-$((60+1))")
		time.Sleep(500 * time.Millisecond)
		return strings.Contains(ws.output(), "vt-61")
	})
}

// console types one command and hands on what comes back.
type console struct {
	in   chan []byte
	mu   sync.Mutex
	seen strings.Builder
}

func (c *console) ReadMessage() (int, []byte, error) {
	m, ok := <-c.in
	if !ok {
		return 0, nil, io.EOF
	}
	return runtime.WSText, m, nil
}

func (c *console) WriteMessage(_ int, data []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.seen.Write(data)
	return nil
}

func (c *console) output() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.seen.String()
}

func checkExec(ctx context.Context, t *testing.T, rt runtime.Runtime) {
	t.Helper()
	ws := &console{in: make(chan []byte, 8)}
	done := make(chan error, 1)
	go func() { done <- rt.ExecAttach(ctx, service, ws) }()
	send := func(m runtime.ExecMessage) {
		raw, _ := json.Marshal(m)
		ws.in <- raw
	}
	send(runtime.ExecMessage{Type: "resize", Cols: 100, Rows: 30})
	send(runtime.ExecMessage{Type: "input", Data: "echo vt-$((6*7)); exit\n"})
	select {
	case err := <-done:
		if err != nil || !strings.Contains(ws.output(), "vt-42") || !strings.Contains(ws.output(), `"exit"`) {
			t.Errorf("exec: %v, %s", err, ws.output())
		}
	case <-time.After(20 * time.Second):
		t.Errorf("exec did not end: %s", ws.output())
	}
	close(ws.in)
}

func checkUpdate(ctx context.Context, t *testing.T, rt runtime.Runtime) {
	t.Helper()
	if !limited() {
		return
	}
	if _, err := rt.UpdateResources(ctx, service, runtime.ResourceConfig{
		CPUCores: 0.25, MemoryMB: 128, RestartPolicy: "always",
	}); err != nil {
		t.Errorf("update: %v", err)
	}
	limits, err := rt.GetResources(ctx, service)
	if err != nil || limits.MemoryMB != 128 || limits.CPUCores != 0.25 || limits.RestartPolicy != "always" {
		t.Errorf("limits after update: %+v, %v", limits, err)
	}
}

func checkNetworks(ctx context.Context, t *testing.T, rt runtime.Runtime) {
	t.Helper()
	// The blue-green alias moves to a container that is running already.
	if err := rt.DisconnectNetwork(ctx, service, network); err != nil {
		t.Errorf("disconnect: %v", err)
	}
	if err := rt.JoinNetwork(ctx, service, runtime.NetworkLink{Network: network, Alias: "vt-moved"}, 0); err != nil {
		t.Errorf("join: %v", err)
	}
	if err := rt.JoinNetwork(ctx, service, runtime.NetworkLink{Network: second, Alias: "vt-other"}, 0); err != nil {
		t.Errorf("join a new network: %v", err)
	}
}

// checkPeer returns the ended peer.
func checkPeer(ctx context.Context, t *testing.T, rt runtime.Runtime) *runtime.ContainerDetails {
	t.Helper()
	var (
		d   *runtime.ContainerDetails
		err error
	)
	// A peer reaches the container by the alias and fails by exit code.
	peer := runtime.ContainerSpec{
		Name: "vt-contract-peer", Image: image, Network: network, Restart: "no",
		Args: []string{"sh", "-c", "getent hosts vt-moved && exit 7"},
	}
	if err := rt.CreateContainer(ctx, peer); err != nil {
		t.Fatal(err)
	}
	eventually(t, "peer ended", func() bool {
		d, err = rt.GetContainer(ctx, peer.Name)
		return err == nil && d.Status == runtime.StatusExited
	})
	if d.ExitCode != 7 || d.Health != "" {
		t.Errorf("peer: exit %d, health %q", d.ExitCode, d.Health)
	}
	if _, err := rt.ContainerStats(ctx, peer.Name); err == nil {
		t.Error("a stopped container counts as idle")
	}
	return d
}

// checkLifecycle returns the name of the container that crashed.
func checkLifecycle(ctx context.Context, t *testing.T, rt runtime.Runtime) string {
	t.Helper()
	// A crash is no stop.
	crash := runtime.ContainerSpec{
		Name: "vt-contract-exit", Image: image, Network: network, Restart: "no", Args: []string{"sh", "-c", "sleep 2; exit 3"},
	}
	if err := rt.CreateContainer(ctx, crash); err != nil {
		t.Fatal(err)
	}

	stop := 1
	if err := rt.StopContainer(ctx, service, runtime.StopOptions{Timeout: &stop}); err != nil {
		t.Errorf("stop: %v", err)
	}
	if err := rt.StartContainer(ctx, service); err != nil {
		t.Errorf("start: %v", err)
	}
	if err := rt.StartContainer(ctx, service); err != nil {
		t.Errorf("start a running container: %v", err)
	}
	if err := rt.RestartContainer(ctx, service, runtime.StopOptions{Timeout: &stop}); err != nil {
		t.Errorf("restart: %v", err)
	}
	// Stopped and gone at once, as a redeploy does it.
	if err := rt.StopContainer(ctx, service, runtime.StopOptions{Timeout: &stop}); err != nil {
		t.Errorf("stop before delete: %v", err)
	}
	if err := rt.StartContainer(ctx, service); err != nil {
		t.Errorf("start again: %v", err)
	}
	if err := rt.DeleteContainer(ctx, service, true); err != nil {
		t.Errorf("delete: %v", err)
	}
	return crash.Name
}

func checkEvents(t *testing.T, seen <-chan runtime.ContainerEvent, d *runtime.ContainerDetails, crash string) {
	t.Helper()
	// The service was stopped, restarted, stopped and deleted while running:
	// each of the four times it died, and each time on request.
	count := map[string]int{}
	for quiet := time.After(8 * time.Second); ; {
		select {
		case e := <-seen:
			count[e.Name+" "+string(e.Type)]++
			if e.Name == d.Name && e.Type == runtime.EventDie && (e.Labels["exitCode"] != "7" || e.ContainerID != d.ID) {
				t.Errorf("die event: %+v", e)
			}
			continue
		case <-quiet:
		}
		break
	}
	for key, n := range map[string]int{
		service + " die": 4, service + " stop": 4, service + " destroy": 1,
		d.Name + " die": 1, d.Name + " stop": 0, crash + " die": 1, crash + " stop": 0,
	} {
		if count[key] != n {
			t.Errorf("%s: %d events, want %d (all: %v)", key, count[key], n, count)
		}
	}
	if count[service+" start"] == 0 {
		t.Error("no start event")
	}
}

// Under cgroups the kernel can kill a process so fast that the runtime never
// learns why: Docker did in 2 of 100 runs, with no event and no OOMKilled. So
// one of a few containers has to be reported.
func checkOOM(ctx context.Context, t *testing.T, rt runtime.Runtime, seen <-chan runtime.ContainerEvent) {
	t.Helper()
	if !limited() {
		return
	}
	const name, tries = "vt-contract-oom", 3
	for try := 1; ; try++ {
		err := rt.CreateContainer(ctx, runtime.ContainerSpec{
			Name: name, Image: image, Network: network, Restart: "no",
			Args:      []string{"sh", "-c", "sleep 1; tail /dev/zero"},
			Resources: runtime.Resources{Memory: 16 << 20},
		})
		if err != nil {
			t.Fatal(err)
		}
		reported, others := awaitOOM(seen, name)
		if reported {
			return
		}
		d, err := rt.GetContainer(ctx, name)
		if err != nil {
			t.Fatalf("running out of memory is not reported, events %v: %v", others, err)
		}
		t.Logf("attempt %d: events %v, %s with exit code %d", try, others, d.Status, d.ExitCode)
		if try == tries {
			t.Errorf("running out of memory is not reported in %d attempts", tries)
			return
		}
		if err := rt.DeleteContainer(ctx, name, true); err != nil {
			t.Fatal(err)
		}
	}
}

// awaitOOM waits for the report, but not long past the end of the container.
func awaitOOM(seen <-chan runtime.ContainerEvent, name string) (bool, []runtime.ContainerEventType) {
	var others []runtime.ContainerEventType
	timer := time.After(30 * time.Second)
	for {
		select {
		case e := <-seen:
			if e.Name != name {
				continue
			}
			if e.Type == runtime.EventOOM {
				return true, nil
			}
			others = append(others, e.Type)
			if e.Type == runtime.EventDie {
				timer = time.After(5 * time.Second)
			}
		case <-timer:
			return false, others
		}
	}
}

func checkBuild(ctx context.Context, t *testing.T, rt runtime.Runtime) {
	t.Helper()
	if err := rt.BuildImage(ctx, "localhost/vt-contract:latest", "FROM alpine:3\nRUN true\n", runtime.BuildOptions{}); err != nil {
		t.Errorf("build: %v", err)
	}
	if in, err := rt.InspectImage(ctx, "localhost/vt-contract:latest"); err != nil || len(in.Cmd) == 0 {
		t.Errorf("inspect image: %+v, %v", in, err)
	}
	if err := rt.BuildImage(ctx, "localhost/vt-contract:latest", "FROM alpine:3\nRUN exit 3\n", runtime.BuildOptions{}); err == nil {
		t.Error("a failed build passes")
	}
	checkContextBuild(ctx, t, rt)
	checkBuildOptions(ctx, t, rt)
	checkRestartLimit(ctx, t, rt)
	checkImageRemoval(ctx, t, rt)
}

// A context does not fit into one call to a worker, and names in it must work
// like in an inline Dockerfile.
func checkContextBuild(ctx context.Context, t *testing.T, rt runtime.Runtime) {
	t.Helper()
	const tag = "localhost/vt-contract-context:latest"
	big := make([]byte, 5<<20)
	_, _ = rand.Read(big)
	sum := fmt.Sprintf("%x", sha256.Sum256(big))
	buildContext := func(command string) io.Reader {
		buf := new(bytes.Buffer)
		tw := tar.NewWriter(buf)
		file := "FROM alpine:3\nCOPY big link /srv/\n" + command + "\nCMD [\"true\"]\n"
		for name, content := range map[string][]byte{"build/Dockerfile": []byte(file), "big": big} {
			_ = tw.WriteHeader(&tar.Header{Name: name, Size: int64(len(content)), Mode: 0o644})
			_, _ = tw.Write(content)
		}
		_ = tw.WriteHeader(&tar.Header{Name: "link", Typeflag: tar.TypeSymlink, Linkname: "big"})
		_ = tw.Close()
		return buf
	}
	check := "RUN echo \"" + sum + "  /srv/big\" | sha256sum -c && test -e /srv/link"
	if err := rt.BuildImageFromContext(ctx, tag, runtime.BuildOptions{Dockerfile: "build/Dockerfile"}, buildContext(check)); err != nil {
		t.Errorf("build from a context: %v", err)
	}
	if err := rt.BuildImageFromContext(ctx, tag, runtime.BuildOptions{Dockerfile: "build/Dockerfile"}, buildContext("RUN exit 3")); err == nil {
		t.Error("a failed build from a context passes")
	}
	_ = rt.DeleteImage(ctx, tag, true)
}

// A worker picks the ports of its containers. Trying the next one relies on a
// taken port being told apart and leaving no container behind.
func checkPortTaken(ctx context.Context, t *testing.T, rt runtime.Runtime) {
	t.Helper()
	held := runtime.ContainerSpec{
		Name: "vt-contract-held", Image: image, Network: network, Args: []string{"sleep", "60"},
		Ports: []runtime.PortBinding{{ContainerPort: 80, HostPort: "29998", Loopback: true}},
	}
	if err := rt.CreateContainer(ctx, held); err != nil {
		t.Fatal(err)
	}
	late := held
	late.Name = "vt-contract-late"
	if err := rt.CreateContainer(ctx, late); !runtime.PortTaken(err) {
		t.Errorf("taken port: %v", err)
	}
	list, err := rt.ListAllContainers(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if slices.ContainsFunc(list, func(c runtime.Container) bool { return c.Name == late.Name }) {
		t.Error("the container that did not start stayed")
	}
	if err := rt.DeleteContainer(ctx, held.Name, true); err != nil {
		t.Errorf("delete %s: %v", held.Name, err)
	}
}

var address = regexp.MustCompile(`inet (\d+\.\d+\.\d+\.\d+)`)

// Projects have networks of their own: one reaches nothing on another, not by
// address either.
func checkIsolation(ctx context.Context, t *testing.T, rt runtime.Runtime) {
	t.Helper()
	host := runtime.ContainerSpec{
		Name: "vt-contract-host", Image: image, Network: network, Restart: "no",
		Args: []string{"sh", "-c", "ip -4 addr show eth0; while true; do echo ok | nc -l -p 8000; done"},
	}
	if err := rt.CreateContainer(ctx, host); err != nil {
		t.Fatal(err)
	}
	var ip string
	eventually(t, "address of the host", func() bool {
		logs, err := rt.ContainerLogs(ctx, host.Name, runtime.LogOptions{Tail: "10"})
		if err != nil {
			return false
		}
		defer func() { _ = logs.Close() }()
		raw, _ := io.ReadAll(logs)
		if m := address.FindSubmatch(raw); m != nil {
			ip = string(m[1])
		}
		return ip != ""
	})
	probe := "for i in 1 2 3; do nc -w 2 " + ip + " 8000 </dev/null | grep -q ok && exit 7; sleep 1; done; exit 8"
	for _, c := range []struct {
		name, network string
		want          int
	}{{"vt-contract-near", network, 7}, {"vt-contract-far", second, 8}} {
		spec := runtime.ContainerSpec{
			Name: c.name, Image: image, Network: c.network, Restart: "no", Args: []string{"sh", "-c", probe},
		}
		if err := rt.CreateContainer(ctx, spec); err != nil {
			t.Fatal(err)
		}
		var d *runtime.ContainerDetails
		eventually(t, c.name+" ended", func() bool {
			var err error
			d, err = rt.GetContainer(ctx, c.name)
			return err == nil && d.Status == runtime.StatusExited
		})
		if d.ExitCode != c.want {
			t.Errorf("%s reaching %s: exit %d, want %d", c.name, ip, d.ExitCode, c.want)
		}
	}
}
