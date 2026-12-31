package docker

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/moby/moby/api/pkg/stdcopy"
	"github.com/moby/moby/client"
)

func (d *Runtime) ExecAttach(ctx context.Context, containerID string, ws runtime.ExecConn) error {
	shell := d.detectShell(ctx, containerID)
	cmd := []string{shell}
	if shell == "redis-cli" {
		cmd = []string{"redis-cli", "-i"}
	}

	execResp, err := d.client.ExecCreate(ctx, containerID, client.ExecCreateOptions{
		AttachStdin:  true,
		AttachStdout: true,
		AttachStderr: true,
		TTY:          true,
		Cmd:          cmd,
	})
	if err != nil {
		return fmt.Errorf("exec create: %w", err)
	}

	resp, err := d.client.ExecAttach(ctx, execResp.ID, client.ExecAttachOptions{TTY: true})
	if err != nil {
		return fmt.Errorf("exec attach: %w", err)
	}
	defer resp.Close()
	defer runtime.Hangup(resp.Conn)

	_, _ = d.client.ExecResize(ctx, execResp.ID, client.ExecResizeOptions{Width: 80, Height: 24})

	shellInfo, _ := json.Marshal(runtime.ExecMessage{Type: "shell", Data: shell})
	_ = ws.WriteMessage(runtime.WSText, shellInfo)

	errCh := make(chan error, 2)

	go func() {
		buf := make([]byte, 4096)
		for {
			n, err := resp.Reader.Read(buf)
			if n > 0 {
				msg := runtime.ExecMessage{Type: "output", Data: string(buf[:n])}
				data, _ := json.Marshal(msg)
				if sendErr := ws.WriteMessage(runtime.WSText, data); sendErr != nil {
					errCh <- sendErr
					return
				}
			}
			if err != nil {
				if err == io.EOF {
					exitMsg, _ := json.Marshal(runtime.ExecMessage{Type: "exit"})
					_ = ws.WriteMessage(runtime.WSText, exitMsg)
				}
				errCh <- err
				return
			}
		}
	}()

	go func() {
		for {
			msgType, raw, err := ws.ReadMessage()
			if err != nil {
				errCh <- err
				return
			}
			if msgType != runtime.WSText && msgType != runtime.WSBinary {
				continue
			}
			var msg runtime.ExecMessage
			if err := json.Unmarshal(raw, &msg); err != nil {
				continue
			}
			switch msg.Type {
			case "input":
				if _, err := resp.Conn.Write([]byte(msg.Data)); err != nil {
					errCh <- err
					return
				}
			case "resize":
				if msg.Cols > 0 && msg.Rows > 0 {
					_, _ = d.client.ExecResize(ctx, execResp.ID, client.ExecResizeOptions{
						Width:  msg.Cols,
						Height: msg.Rows,
					})
				}
			case "close":
				errCh <- nil
				return
			}
		}
	}()

	select {
	case <-ctx.Done():
	case <-errCh: //nolint:errcheck
	}
	return nil
}

func (d *Runtime) detectShell(ctx context.Context, containerID string) string {
	if d.canExec(ctx, containerID, "/bin/bash") {
		return "/bin/bash"
	}
	return "/bin/sh"
}

func (d *Runtime) canExec(ctx context.Context, containerID string, binary string) bool {
	execResp, err := d.client.ExecCreate(ctx, containerID, client.ExecCreateOptions{
		AttachStdout: true,
		AttachStderr: true,
		Cmd:          []string{binary, "-c", "exit 0"},
	})
	if err != nil {
		return false
	}
	resp, err := d.client.ExecAttach(ctx, execResp.ID, client.ExecAttachOptions{})
	if err != nil {
		return false
	}
	// The exit code is set once the output has ended.
	_, _ = io.Copy(io.Discard, resp.Reader)
	resp.Close()
	inspect, err := d.client.ExecInspect(ctx, execResp.ID, client.ExecInspectOptions{})
	if err != nil {
		return false
	}
	return inspect.ExitCode == 0
}

// maxOutput is more than any command of Tidefly prints.
const maxOutput = 1 << 20

// Output runs cmd in the container and returns its standard output.
func (d *Runtime) Output(ctx context.Context, containerID string, cmd []string) ([]byte, error) {
	created, err := d.client.ExecCreate(ctx, containerID, client.ExecCreateOptions{
		AttachStdout: true, AttachStderr: true, Cmd: cmd,
	})
	if err != nil {
		return nil, fmt.Errorf("exec create: %w", err)
	}
	resp, err := d.client.ExecAttach(ctx, created.ID, client.ExecAttachOptions{})
	if err != nil {
		return nil, fmt.Errorf("exec attach: %w", err)
	}
	defer resp.Close()
	stop := context.AfterFunc(ctx, resp.Close)
	defer stop()
	var out bytes.Buffer
	if _, err := stdcopy.StdCopy(&out, io.Discard, io.LimitReader(resp.Reader, maxOutput)); err != nil {
		return nil, fmt.Errorf("exec output: %w", err)
	}
	inspect, err := d.client.ExecInspect(ctx, created.ID, client.ExecInspectOptions{})
	if err != nil {
		return nil, fmt.Errorf("exec inspect: %w", err)
	}
	if inspect.ExitCode != 0 {
		return nil, fmt.Errorf("%s exited with %d", cmd[0], inspect.ExitCode)
	}
	return out.Bytes(), nil
}
