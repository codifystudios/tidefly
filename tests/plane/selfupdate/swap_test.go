package selfupdate_test

import (
	"cmp"
	"context"
	"net/netip"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/mount"
	"github.com/moby/moby/api/types/network"
	"github.com/moby/moby/client"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime/docker"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime/podman"
	"github.com/codifystudios/tidefly/internal/plane/selfupdate"
)

const (
	name = "vt-swap"
	port = "28765"
)

var web = network.MustParsePort("80/tcp")

// open connects to the runtime named by TEST_RUNTIME, both ways.
func open(t *testing.T) (*client.Client, runtime.Runtime) {
	t.Helper()
	kind, socket := os.Getenv("TEST_RUNTIME"), os.Getenv("TEST_RUNTIME_SOCKET")
	var (
		rt  runtime.Runtime
		err error
	)
	switch kind {
	case "docker":
		if socket == "" {
			socket = strings.TrimPrefix(cmp.Or(os.Getenv("DOCKER_HOST"), "/var/run/docker.sock"), "unix://")
		}
		rt, err = docker.New(socket, nil)
	case "podman":
		if socket == "" {
			socket = runtime.DefaultPodmanSocket()
		}
		rt, err = podman.New(socket, nil)
	default:
		t.Skip("TEST_RUNTIME is not set")
	}
	if err != nil {
		t.Fatal(err)
	}
	cli, err := client.New(client.WithHost("unix://" + socket))
	if err != nil {
		t.Fatal(err)
	}
	return cli, rt
}

func inspect(ctx context.Context, t *testing.T, cli *client.Client) container.InspectResponse {
	t.Helper()
	c, err := cli.ContainerInspect(ctx, name, client.ContainerInspectOptions{})
	if err != nil {
		t.Fatal(err)
	}
	return c.Container
}

func TestSwap(t *testing.T) {
	cli, rt := open(t)
	ctx := context.Background()
	networks := []string{"vt-swap-a", "vt-swap-b"}
	remove := func() {
		for _, c := range []string{name, name + "_old", name + "_updater"} {
			_, _ = cli.ContainerRemove(ctx, c, client.ContainerRemoveOptions{Force: true})
		}
		for _, n := range networks {
			_, _ = cli.NetworkRemove(ctx, n, client.NetworkRemoveOptions{})
		}
		for _, tag := range []string{"1", "2", "sick", "bad", "broken", "latest"} {
			_ = rt.DeleteImage(ctx, "localhost/vt-swap:"+tag, true)
		}
	}
	remove()
	t.Cleanup(remove)
	for tag, cmd := range map[string]string{
		"1": `["sleep", "600"]`, "2": `["sleep", "601"]`, "sick": `["sleep", "602"]`,
		"bad": `["false"]`, "broken": `["/nothing"]`,
	} {
		// sleep ignores the usual stop signal, which costs half a minute a swap.
		file := "FROM docker.io/library/alpine:3\nSTOPSIGNAL SIGKILL\nENV VERSION=" + tag +
			"\nLABEL version=" + tag + "\nCMD " + cmd + "\n"
		if err := rt.BuildImage(ctx, "localhost/vt-swap:"+tag, file, runtime.BuildOptions{}); err != nil {
			t.Fatal(err)
		}
	}
	for _, n := range networks {
		if _, err := cli.NetworkCreate(ctx, n, client.NetworkCreateOptions{Driver: "bridge"}); err != nil {
			t.Fatal(err)
		}
	}
	created, err := cli.ContainerCreate(ctx, client.ContainerCreateOptions{Name: name, Config: &container.Config{
		Image: "localhost/vt-swap:1", Env: []string{"OWN=yes"}, Labels: map[string]string{"own": "yes"},
		ExposedPorts: network.PortSet{web: {}},
		Healthcheck: &container.HealthConfig{
			Test: []string{"CMD-SHELL", `test "$VERSION" != sick`}, Interval: time.Second, Retries: 2,
		},
	}, HostConfig: &container.HostConfig{
		NetworkMode:   container.NetworkMode(networks[0]),
		RestartPolicy: container.RestartPolicy{Name: container.RestartPolicyUnlessStopped},
		PortBindings:  network.PortMap{web: {{HostIP: netip.MustParseAddr("127.0.0.1"), HostPort: port}}},
	}, NetworkingConfig: &network.NetworkingConfig{EndpointsConfig: map[string]*network.EndpointSettings{
		networks[0]: {Aliases: []string{"vt-alias"}},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := cli.NetworkConnect(ctx, networks[1], client.NetworkConnectOptions{Container: created.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err := cli.ContainerStart(ctx, created.ID, client.ContainerStartOptions{}); err != nil {
		t.Fatal(err)
	}

	if err := selfupdate.Swap(ctx, cli, name, "localhost/vt-swap:2"); err != nil {
		t.Fatal(err)
	}
	next := inspect(ctx, t, cli)
	checkSwapped(t, next, networks)
	if _, err := cli.ContainerInspect(ctx, name+"_old", client.ContainerInspectOptions{}); err == nil {
		t.Error("the old container is left")
	}

	// A version that is unhealthy, ends, cannot start or does not exist leaves
	// the running one.
	for _, tag := range []string{"sick", "bad", "broken", "none"} {
		image := "localhost/vt-swap:" + tag
		err := selfupdate.Swap(ctx, cli, name, image)
		if err == nil {
			t.Errorf("%s: no error", image)
		}
		t.Log(err)
		if now := inspect(ctx, t, cli); now.ID != next.ID || !now.State.Running {
			t.Errorf("%s: the old container does not serve: %s", image, now.State.Status)
		}
	}

	checkProbe(ctx, t, cli)
	checkHandOver(ctx, t, cli)
}

// An image without healthcheck of its own is asked with a probe, as the agent is.
func checkProbe(ctx context.Context, t *testing.T, cli *client.Client) {
	t.Helper()
	before := inspect(ctx, t, cli)
	// The update gives up; the context ends the wait before healthWait does.
	short, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	if err := selfupdate.Swap(short, cli, name, "localhost/vt-swap:2", "false"); err == nil {
		t.Error("a probe that never passes: no error")
	}
	if now := inspect(ctx, t, cli); now.ID != before.ID || !now.State.Running {
		t.Errorf("the old container does not serve: %s", now.State.Status)
	}
	if err := selfupdate.Swap(ctx, cli, name, "localhost/vt-swap:2", "true"); err != nil {
		t.Fatal(err)
	}
	if now := inspect(ctx, t, cli); now.ID == before.ID || !now.State.Running {
		t.Errorf("not replaced: %s", now.State.Status)
	}
}

// The helper that replaces a container is another one, which then reports.
func checkHandOver(ctx context.Context, t *testing.T, cli *client.Client) {
	t.Helper()
	helper := selfupdate.Helper{Binary: "/bin/true", Socket: "/var/run/docker.sock"}
	// Without the socket there is nothing a helper could do.
	if err := selfupdate.HandOver(ctx, cli, name, "localhost/vt-swap:2", helper); err == nil {
		t.Error("a container without the socket: no error")
	}
	// Any directory stands in for the socket: the helper here does nothing.
	helper.Socket = "/stand-in"
	source := t.TempDir()
	_, _ = cli.ContainerRemove(ctx, name, client.ContainerRemoveOptions{Force: true})
	created, err := cli.ContainerCreate(ctx, client.ContainerCreateOptions{
		Name: name, Config: &container.Config{Image: "localhost/vt-swap:1"},
		HostConfig: &container.HostConfig{
			Mounts: []mount.Mount{{Type: mount.TypeBind, Source: source, Target: helper.Socket}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := cli.ContainerStart(ctx, created.ID, client.ContainerStartOptions{}); err != nil {
		t.Fatal(err)
	}
	if err := selfupdate.HandOver(ctx, cli, name, "localhost/vt-swap:2", helper); err != nil {
		t.Fatal(err)
	}
	found, err := cli.ContainerInspect(ctx, name+"_updater", client.ContainerInspectOptions{})
	if err != nil {
		t.Fatal(err)
	}
	c := found.Container
	if !slices.Contains(c.Config.Entrypoint, selfupdate.Flag) || len(c.Mounts) != 1 ||
		c.Mounts[0].Destination != "/var/run/docker.sock" {
		t.Errorf("helper: %v %+v", c.Config.Entrypoint, c.Mounts)
	}

	// What the helper does, run here. The new image gets the tag of the Compose files.
	t.Setenv("TIDEFLY_UPDATER_CONTAINER", name)
	t.Setenv("TIDEFLY_UPDATER_IMAGE", "localhost/vt-swap:2")
	t.Setenv("DOCKER_HOST", cli.DaemonHost())
	if !selfupdate.Finish() {
		t.Fatal("the update failed")
	}
	if now := inspect(ctx, t, cli); now.Config.Labels["version"] != "2" {
		t.Errorf("labels: %v", now.Config.Labels)
	}
	if _, err := cli.ImageInspect(ctx, "localhost/vt-swap:latest"); err != nil {
		t.Errorf("latest: %v", err)
	}
}

func checkSwapped(t *testing.T, c container.InspectResponse, networks []string) {
	t.Helper()
	if c.State.Health == nil || c.State.Health.Status != container.Healthy {
		t.Errorf("health: %+v", c.State.Health)
	}
	if !c.State.Running || c.Config.Labels["own"] != "yes" || c.Config.Labels["version"] != "2" ||
		!slices.Contains(c.Config.Env, "OWN=yes") || !slices.Contains(c.Config.Env, "VERSION=2") ||
		!slices.Contains(c.Config.Cmd, "601") {
		t.Errorf("setup: %s env %v labels %v cmd %v", c.State.Status, c.Config.Env, c.Config.Labels, c.Config.Cmd)
	}
	for _, n := range networks {
		if c.NetworkSettings.Networks[n] == nil {
			t.Errorf("not on %s", n)
		}
	}
	if e := c.NetworkSettings.Networks[networks[0]]; e == nil || !slices.Contains(e.Aliases, "vt-alias") {
		t.Error("the alias is gone")
	}
	if b := c.HostConfig.PortBindings[web]; len(b) != 1 || b[0].HostPort != port {
		t.Errorf("ports: %v", c.HostConfig.PortBindings)
	}
	if c.HostConfig.RestartPolicy.Name != container.RestartPolicyUnlessStopped {
		t.Errorf("restart policy: %s", c.HostConfig.RestartPolicy.Name)
	}
}
