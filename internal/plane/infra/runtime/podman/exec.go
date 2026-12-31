package podman

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/codifystudios/podkit/api/types/exec"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
)

func (p *Runtime) ExecAttach(ctx context.Context, containerID string, ws runtime.ExecConn) error {
	shell := "/bin/sh"
	if p.canExec(ctx, containerID, "/bin/bash") {
		shell = "/bin/bash"
	}

	id, err := p.c.ExecCreate(ctx, containerID, exec.CreateOptions{
		AttachStdin: true, AttachStdout: true, AttachStderr: true, Tty: true, Cmd: []string{shell},
	})
	if err != nil {
		return fmt.Errorf("podman exec create: %w", err)
	}

	shellInfo, _ := json.Marshal(runtime.ExecMessage{Type: "shell", Data: shell})
	_ = ws.WriteMessage(runtime.WSText, shellInfo)

	conn, err := p.c.ExecAttach(ctx, id, exec.StartOptions{Tty: true, Height: 24, Width: 80})
	if err != nil {
		return fmt.Errorf("podman exec start: %w", err)
	}
	defer func() { _ = conn.Close() }()
	defer runtime.Hangup(conn)

	errCh := make(chan error, 2)

	go func() {
		buf := make([]byte, 4096)
		for {
			n, readErr := conn.Read(buf)
			if n > 0 {
				data, _ := json.Marshal(runtime.ExecMessage{Type: "output", Data: string(buf[:n])})
				if sendErr := ws.WriteMessage(runtime.WSText, data); sendErr != nil {
					errCh <- sendErr
					return
				}
			}
			if readErr != nil {
				if errors.Is(readErr, io.EOF) {
					exit, _ := json.Marshal(runtime.ExecMessage{Type: "exit"})
					_ = ws.WriteMessage(runtime.WSText, exit)
				}
				errCh <- readErr
				return
			}
		}
	}()

	go func() {
		for {
			msgType, raw, readErr := ws.ReadMessage()
			if readErr != nil {
				errCh <- readErr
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
				if _, writeErr := conn.Write([]byte(msg.Data)); writeErr != nil {
					errCh <- writeErr
					return
				}
			case "resize":
				if msg.Cols > 0 && msg.Rows > 0 {
					_ = p.c.ExecResize(ctx, id, exec.ResizeOptions{Height: uint16(msg.Rows), Width: uint16(msg.Cols)})
				}
			case "close":
				errCh <- nil
				return
			}
		}
	}()

	select {
	case <-ctx.Done():
	case <-errCh: //nolint:errcheck // any end of either side ends the session
	}
	return nil
}

func (p *Runtime) canExec(ctx context.Context, containerID, binary string) bool {
	id, err := p.c.ExecCreate(ctx, containerID, exec.CreateOptions{
		AttachStdout: true, AttachStderr: true, Cmd: []string{binary, "-c", "exit 0"},
	})
	if err != nil {
		return false
	}
	conn, err := p.c.ExecAttach(ctx, id, exec.StartOptions{})
	if err != nil {
		return false
	}
	// The exit code is set once the output has ended.
	_, _ = io.Copy(io.Discard, conn)
	_ = conn.Close()
	session, err := p.c.ExecInspect(ctx, id)
	return err == nil && session.ExitCode == 0
}
