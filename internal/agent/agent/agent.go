package agent

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"runtime"
	"sync"
	"time"

	"github.com/codifystudios/tidefly/internal/agent/config"
	"github.com/codifystudios/tidefly/internal/agent/update"
	containers "github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"

	agentpb "github.com/codifystudios/tidefly/internal/proto"
)

type Agent struct {
	update  update.Updater
	cfg     *config.Config
	version string
	id      string
	rt      *RuntimeClient
}

func New(cfg *config.Config, version string) (*Agent, error) {
	rt, err := NewRuntimeClient(cfg.Runtime.Type, cfg.Runtime.SocketPath)
	if err != nil {
		return nil, err
	}
	a := newAgent(cfg, version, rt)
	a.update = update.Replace(cfg, rt.rt.RefreshImage)
	return a, nil
}

// NewWith returns an agent for a runtime that is there already.
func NewWith(cfg *config.Config, version string, rt containers.Runtime) *Agent {
	return newAgent(cfg, version, &RuntimeClient{rt: rt})
}

// SetUpdater sets how the agent replaces itself.
func (a *Agent) SetUpdater(u update.Updater) { a.update = u }

func newAgent(cfg *config.Config, version string, rt *RuntimeClient) *Agent {
	id := cfg.Agent.ID
	if id == "" {
		id = uuid.New().String()
	}
	return &Agent{cfg: cfg, version: version, id: id, rt: rt, update: update.Unavailable}
}

func (a *Agent) Run(ctx context.Context) error {
	a.rt.warnAboutLimits(ctx)

	// A new PLANE_TOKEN is an explicit instruction to (re-)register —
	// most commonly used to recover a worker after the Plane's CA was
	// rotated or the DB was reset, where stale local certs would otherwise
	// silently keep being used and fail TLS validation against the new CA
	// with a confusing "signed by unknown authority" error instead of a
	// clear re-registration.
	if id, ok := a.cfg.Registration(); ok {
		a.id = id
	} else if a.cfg.Plane.Token != "" {
		if a.cfg.IsRegistered() {
			slog.Info("agent: PLANE_TOKEN present — forcing re-registration (discarding existing certs)")
		} else {
			slog.Info("agent: not registered, starting registration")
		}
		if err := a.register(ctx); err != nil {
			return fmt.Errorf("registration failed: %w", err)
		}
		slog.Info("agent: registration complete")
	} else if !a.cfg.IsRegistered() {
		return fmt.Errorf("agent has no certs and no PLANE_TOKEN was provided — set PLANE_TOKEN to register")
	}

	// A marker of the agent before this one says nothing about it.
	update.Forget(a.cfg)
	go a.startRenewalLoop(ctx)
	go a.serveWorkerLink(ctx)

	for {
		select {
		case <-ctx.Done():
			return nil
		default:
		}

		slog.Info("agent: connecting to plane", "endpoint", a.cfg.Plane.Endpoint)
		if err := a.connect(ctx); err != nil {
			slog.Error("agent: connection lost", "error", err)
		}

		select {
		case <-ctx.Done():
			return nil
		case <-time.After(a.cfg.Plane.RetryDelay):
			slog.Info("agent: retrying connection", "delay", a.cfg.Plane.RetryDelay)
		}
	}
}

// ── Registration ──────────────────────────────────────────────────────────────

type registerRequest struct {
	Token        string `json:"token"`
	WorkerID     string `json:"worker_id"`
	Name         string `json:"name"`
	AgentVersion string `json:"agent_version"`
	OS           string `json:"os"`
	Arch         string `json:"arch"`
	RuntimeType  string `json:"runtime_type"`
}

type registerResponse struct {
	WorkerID  string `json:"worker_id"`
	CertPEM   string `json:"cert_pem"`
	KeyPEM    string `json:"key_pem"`
	CACertPEM string `json:"ca_cert_pem"`
	ExpiresAt string `json:"expires_at"`
}

func (a *Agent) register(ctx context.Context) error {
	if a.cfg.Plane.Token == "" {
		return fmt.Errorf("PLANE_TOKEN is required for registration")
	}

	body, _ := json.Marshal(
		registerRequest{
			Token:        a.cfg.Plane.Token,
			WorkerID:     a.id,
			Name:         a.cfg.Agent.Name,
			AgentVersion: a.version,
			OS:           runtime.GOOS,
			Arch:         runtime.GOARCH,
			RuntimeType:  a.cfg.Runtime.Type,
		},
	)

	address, err := a.planeURL()
	if err != nil {
		return err
	}
	url := address + "/api/v1/agent/register"

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("registration request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("registration failed (%d): %s", resp.StatusCode, string(b))
	}

	var reg registerResponse
	if err := json.NewDecoder(resp.Body).Decode(&reg); err != nil {
		return fmt.Errorf("decode registration response: %w", err)
	}

	if err := os.MkdirAll(a.cfg.CertDir(), 0700); err != nil {
		return fmt.Errorf("create cert dir: %w", err)
	}
	if err := os.WriteFile(a.cfg.Plane.CertFile, []byte(reg.CertPEM), 0600); err != nil {
		return err
	}
	if err := os.WriteFile(a.cfg.Plane.KeyFile, []byte(reg.KeyPEM), 0600); err != nil {
		return err
	}
	if err := os.WriteFile(a.cfg.Plane.CAFile, []byte(reg.CACertPEM), 0600); err != nil {
		return err
	}

	a.id = reg.WorkerID
	if err := a.cfg.SaveRegistration(a.id); err != nil {
		slog.Warn("agent: registration not noted, a restart may ask for a new token", "error", err)
	}
	slog.Info("agent: certs saved", "cert", a.cfg.Plane.CertFile, "expires_at", reg.ExpiresAt)

	patchEnvAfterRegistration(a.cfg.Agent.EnvFile, a.id)

	return nil
}

// localAddress is the address of this server on the way to the plane. Asking
// over UDP sends nothing.
func localAddress(ctx context.Context, endpoint string) string {
	// Slow name resolution must not hold up the hello.
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	conn, err := (&net.Dialer{}).DialContext(ctx, "udp", endpoint)
	if err != nil {
		return ""
	}
	defer func() { _ = conn.Close() }()
	host, _, _ := net.SplitHostPort(conn.LocalAddr().String())
	return host
}

// ── gRPC Connect ──────────────────────────────────────────────────────────────

func (a *Agent) connect(ctx context.Context) error {
	// What a connection started ends with it: the plane no longer waits.
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	tlsCfg, err := a.buildTLSConfig()
	if err != nil {
		return fmt.Errorf("build TLS config: %w", err)
	}

	conn, err := grpc.NewClient(
		a.cfg.Plane.Endpoint,
		grpc.WithTransportCredentials(credentials.NewTLS(tlsCfg)),
	)
	if err != nil {
		return fmt.Errorf("grpc dial: %w", err)
	}
	defer func() { _ = conn.Close() }()

	client := agentpb.NewAgentServiceClient(conn)

	stream, err := client.Connect(ctx)
	if err != nil {
		return fmt.Errorf("open stream: %w", err)
	}

	stream = &lockedStream{AgentService_ConnectClient: stream}
	slog.Info("agent: stream opened, sending hello")

	cores, memMB := capacity()
	if err := stream.Send(
		&agentpb.AgentMessage{
			MessageId: uuid.New().String(),
			WorkerId:  a.id,
			Payload: &agentpb.AgentMessage_Hello{
				Hello: &agentpb.AgentHello{
					AgentVersion: a.version,
					Os:           runtime.GOOS,
					Arch:         runtime.GOARCH,
					RuntimeType:  a.cfg.Runtime.Type,
					Hostname:     a.cfg.Agent.Name,
					CpuCores:     cores,
					MemTotalMb:   memMB,
					Address:      a.cfg.Agent.Address,
					LocalAddress: localAddress(ctx, a.cfg.Plane.Endpoint),
				},
			},
		},
	); err != nil {
		return fmt.Errorf("send hello: %w", err)
	}

	heartbeatDone := make(chan struct{})
	go a.heartbeatLoop(ctx, stream, heartbeatDone)
	defer close(heartbeatDone)

	// A call whose answer cannot reach the plane anymore is given up.
	calls, cancel := context.WithCancel(ctx)
	defer cancel()
	handler := NewCommandHandler(stream, a.rt)
	handler.accepted = func() { update.Note(a.cfg, a.version) }
	handler.update = a.update
	defer handler.Close()
	defer update.Forget(a.cfg)
	for {
		msg, err := stream.Recv()
		if err != nil {
			return fmt.Errorf("recv: %w", err)
		}
		if err := handler.Handle(calls, msg); err != nil {
			slog.Error("agent: handle command error", "error", err)
		}
	}
}

func (a *Agent) heartbeatLoop(ctx context.Context, stream agentpb.AgentService_ConnectClient, done chan struct{}) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-done:
			return
		case <-ticker.C:
			cpu, mem := collectQuickMetrics()
			containerCount := a.countContainers(ctx)
			_ = stream.Send(
				&agentpb.AgentMessage{
					MessageId: uuid.New().String(),
					WorkerId:  a.id,
					Payload: &agentpb.AgentMessage_Heartbeat{
						Heartbeat: &agentpb.AgentHeartbeat{
							Timestamp:      time.Now().UnixMilli(),
							CpuPercent:     cpu,
							MemPercent:     mem,
							ContainerCount: int32(containerCount),
						},
					},
				},
			)
		}
	}
}

// lockedStream lets the heartbeat and the commands send side by side, which a
// stream alone does not allow.
type lockedStream struct {
	agentpb.AgentService_ConnectClient
	sending sync.Mutex
}

func (s *lockedStream) Send(m *agentpb.AgentMessage) error {
	s.sending.Lock()
	defer s.sending.Unlock()
	return s.AgentService_ConnectClient.Send(m)
}

// ── TLS ───────────────────────────────────────────────────────────────────────

func (a *Agent) buildTLSConfig() (*tls.Config, error) {
	cert, err := tls.LoadX509KeyPair(a.cfg.Plane.CertFile, a.cfg.Plane.KeyFile)
	if err != nil {
		return nil, fmt.Errorf("load client cert: %w", err)
	}
	caPEM, err := os.ReadFile(a.cfg.Plane.CAFile)
	if err != nil {
		return nil, fmt.Errorf("read CA cert: %w", err)
	}
	block, _ := pem.Decode(caPEM)
	if block == nil {
		return nil, fmt.Errorf("decode CA PEM")
	}
	caCert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("parse CA cert: %w", err)
	}
	pool := x509.NewCertPool()
	pool.AddCert(caCert)

	host := a.cfg.Plane.Endpoint
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}

	return &tls.Config{
		Certificates:     []tls.Certificate{cert},
		RootCAs:          pool,
		ServerName:       host,
		MinVersion:       tls.VersionTLS13,
		CurvePreferences: []tls.CurveID{tls.X25519MLKEM768},
	}, nil
}

// ── helpers ───────────────────────────────────────────────────────────────────

func grpcToHTTP(grpcEndpoint string) string {
	if v := os.Getenv("PLANE_HTTP_ENDPOINT"); v != "" {
		return v
	}
	host := grpcEndpoint
	for i := len(grpcEndpoint) - 1; i >= 0; i-- {
		if grpcEndpoint[i] == ':' {
			host = grpcEndpoint[:i]
			break
		}
	}
	return "https://" + host
}

func (a *Agent) countContainers(ctx context.Context) int {
	list, err := a.rt.rt.ListContainers(ctx, true)
	if err != nil {
		return 0
	}
	count := 0
	for _, c := range list {
		if containers.Owned(c.Labels) && c.State == "running" {
			count++
		}
	}
	return count
}
