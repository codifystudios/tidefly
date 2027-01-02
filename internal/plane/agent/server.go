package agent

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/netip"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/codifystudios/tidefly/internal/plane/platform/ca"
	"github.com/codifystudios/tidefly/internal/plane/platform/eventbus"
	proto "github.com/codifystudios/tidefly/internal/proto"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"
	"gorm.io/gorm"

	"github.com/codifystudios/tidefly/internal/plane/models"
)

const (
	defaultGRPCPort = ":7443"
)

// Server is the gRPC server running on the Plane.
// Workers connect to it via mTLS and establish a bidirectional stream.
type Server struct {
	proto.UnimplementedAgentServiceServer

	db        *gorm.DB
	caService *ca.Service
	bus       *eventbus.Bus
	registry  *Registry
	grpcSrv   *grpc.Server
	port      string
	hidden    func(context.Context) bool
}

// HideClients says whether the runtime of the plane hides the addresses
// connections come from.
func (s *Server) HideClients(hidden func(context.Context) bool) { s.hidden = hidden }

func NewServer(db *gorm.DB, caService *ca.Service, bus *eventbus.Bus, port string) *Server {
	if port == "" {
		port = defaultGRPCPort
	}
	return &Server{
		db:        db,
		caService: caService,
		bus:       bus,
		registry:  NewRegistry(),
		port:      port,
	}
}

// Start builds the mTLS gRPC server and starts listening.
// Blocks until ctx is canceled.
func (s *Server) Start(ctx context.Context) error {
	tlsCfg, err := s.buildTLSConfig()
	if err != nil {
		return fmt.Errorf("agent server: build TLS config: %w", err)
	}

	creds := credentials.NewTLS(tlsCfg)
	s.grpcSrv = grpc.NewServer(
		grpc.Creds(creds),
		grpc.KeepaliveParams(keepaliveParams()),
		grpc.KeepaliveEnforcementPolicy(keepalivePolicy()),
	)

	proto.RegisterAgentServiceServer(s.grpcSrv, s)

	lis, err := (&net.ListenConfig{}).Listen(ctx, "tcp", s.port)
	if err != nil {
		return fmt.Errorf("agent server: listen %s: %w", s.port, err)
	}

	slog.Info("agent server: listening", "port", s.port)

	errCh := make(chan error, 1)
	go func() { errCh <- s.grpcSrv.Serve(lis) }()

	select {
	case <-ctx.Done():
		slog.Info("agent server: shutting down")
		s.grpcSrv.GracefulStop()
		return nil
	case err := <-errCh:
		return fmt.Errorf("agent server: %w", err)
	}
}

// Registry returns the worker registry (used by other manifest to send commands).
func (s *Server) Registry() *Registry {
	return s.registry
}

// ── AgentService implementation ───────────────────────────────────────────────

func (s *Server) Ping(_ context.Context, req *proto.PingRequest) (*proto.PingResponse, error) {
	var worker models.WorkerNode
	if err := s.db.Where("id = ? AND status != ?", req.WorkerId, models.WorkerStatusRevoked).
		First(&worker).Error; err != nil {
		return nil, status.Error(codes.Unauthenticated, "worker not found or revoked")
	}

	return &proto.PingResponse{
		PlaneVersion: "0.1.0",
		Timestamp:    time.Now().UnixMilli(),
	}, nil
}

func (s *Server) Connect(stream proto.AgentService_ConnectServer) error {
	workerID, err := workerIDFromContext(stream.Context())
	if err != nil {
		return status.Error(codes.Unauthenticated, "could not identify worker from certificate")
	}

	var worker models.WorkerNode
	if err := s.db.Where("id = ? AND status != ?", workerID, models.WorkerStatusRevoked).
		First(&worker).Error; err != nil {
		return status.Error(codes.Unauthenticated, "worker not found or revoked")
	}

	peerIP := ""
	if p, ok := peer.FromContext(stream.Context()); ok {
		if addr, ok := p.Addr.(*net.TCPAddr); ok {
			peerIP = addr.IP.String()
		}
	}

	conn := s.registry.Register(workerID, stream)
	// A worker that was revoked or reconnected is not marked disconnected here.
	defer func() {
		if s.registry.Unregister(conn) {
			s.markDisconnected(&worker)
		}
	}()

	slog.Info("agent server: worker connected", "worker_id", workerID, "ip", peerIP)

	// Publish connected event
	s.bus.Publish(eventbus.Event{
		Type:  eventbus.EventWorkerUpdated,
		Topic: eventbus.TopicWorkers,
		Payload: eventbus.WorkerUpdatedPayload{
			ID:     workerID,
			Name:   worker.Name,
			Status: string(models.WorkerStatusConnected),
		},
	})

	if err := s.handleHello(stream, conn, &worker, peerIP); err != nil {
		return err
	}

	return s.serve(stream, &worker, conn)
}

// serve reads the messages of a worker until its stream or its connection ends.
func (s *Server) serve(stream proto.AgentService_ConnectServer, worker *models.WorkerNode, conn *WorkerConn) error {
	messages := make(chan *proto.AgentMessage)
	failed := make(chan error, 1)
	// Recv blocks, so it cannot watch the connection itself. Returning ends it.
	go func() {
		for {
			msg, err := stream.Recv()
			if err != nil {
				failed <- err
				return
			}
			select {
			case messages <- msg:
			case <-conn.done:
				return
			}
		}
	}()

	for {
		select {
		case <-conn.done:
			slog.Info("agent server: connection ended", "worker_id", worker.ID)
			return nil
		case err := <-failed:
			if errors.Is(err, io.EOF) || stream.Context().Err() != nil {
				slog.Info("agent server: worker disconnected", "worker_id", worker.ID)
				return nil
			}
			slog.Error("agent server: recv error", "worker_id", worker.ID, "error", err)
			return status.Error(codes.Internal, "recv error")
		case msg := <-messages:
			s.handleMessage(stream.Context(), worker, msg, conn)
		}
	}
}

// ── message handling ──────────────────────────────────────────────────────────

func (s *Server) handleHello(stream proto.AgentService_ConnectServer, conn *WorkerConn, worker *models.WorkerNode, ip string) error {
	msg, err := stream.Recv()
	if err != nil {
		return status.Error(codes.Internal, "failed to receive hello")
	}

	hello, ok := msg.Payload.(*proto.AgentMessage_Hello)
	if !ok {
		return status.Error(codes.InvalidArgument, "expected AgentHello as first message")
	}

	hidden := s.hidden != nil && s.hidden(stream.Context())
	address := Address(hello.Hello.Address, hello.Hello.LocalAddress, ip, hidden)
	if hello.Hello.Address != "" && address != hello.Hello.Address {
		slog.Warn("agent server: AGENT_ADDRESS is no address or name", "worker_id", worker.ID)
	}
	worker.MarkConnected(address, hello.Hello.AgentVersion)
	worker.OS = hello.Hello.Os
	worker.Arch = hello.Hello.Arch
	worker.RuntimeType = hello.Hello.RuntimeType
	if hello.Hello.CpuCores > 0 {
		worker.CPUCores = hello.Hello.CpuCores
	}
	if hello.Hello.MemTotalMb > 0 {
		worker.MemTotalMB = hello.Hello.MemTotalMb
	}
	judgeUpdate(worker)
	s.db.Save(worker)

	return conn.SendNoWait(
		&proto.PlaneMessage{
			CommandId: "hello-ack",
			WorkerId:  worker.ID,
			Payload: &proto.PlaneMessage_Ack{
				Ack: &proto.PlaneAck{Accepted: true},
			},
		},
	)
}

func (s *Server) handleMessage(
	_ context.Context,
	worker *models.WorkerNode,
	msg *proto.AgentMessage,
	conn *WorkerConn,
) {
	switch p := msg.Payload.(type) {
	case *proto.AgentMessage_Heartbeat:
		hb := p.Heartbeat
		worker.UpdateHeartbeat(hb.CpuPercent, hb.MemPercent, hb.ContainerCount)
		if err := s.db.Model(worker).Updates(
			map[string]any{
				"last_seen_at":    worker.LastSeenAt,
				"cpu_percent":     worker.CPUPercent,
				"mem_percent":     worker.MemPercent,
				"container_count": worker.ContainerCount,
			},
		).Error; err != nil {
			slog.Warn("agent server: heartbeat update failed", "worker_id", worker.ID, "error", err)
		}
		slog.Debug(
			"agent server: heartbeat",
			"worker_id", worker.ID,
			"containers", hb.ContainerCount,
			"cpu", hb.CpuPercent,
			"mem", hb.MemPercent,
		)
		// Publish heartbeat over WS so frontend updates reactively
		s.bus.Publish(eventbus.Event{
			Type:  eventbus.EventWorkerUpdated,
			Topic: eventbus.TopicWorkers,
			Payload: eventbus.WorkerUpdatedPayload{
				ID:             worker.ID,
				Name:           worker.Name,
				Status:         string(models.WorkerStatusConnected),
				CPUPercent:     hb.CpuPercent,
				MemPercent:     hb.MemPercent,
				ContainerCount: hb.ContainerCount,
			},
		})

	case *proto.AgentMessage_CommandAck:
		conn.EndLog(p.CommandAck.CommandId, "")

	case *proto.AgentMessage_ContainerLogs:
		conn.PushLog(p.ContainerLogs)

	case *proto.AgentMessage_RuntimeResult:
		conn.resolveResult(p.RuntimeResult.CommandId, p.RuntimeResult)

	case *proto.AgentMessage_Stream:
		conn.deliver(p.Stream)

	case *proto.AgentMessage_Error:
		slog.Error(
			"agent server: worker error",
			"worker_id", worker.ID,
			"code", p.Error.Code,
			"message", p.Error.Message,
		)
		conn.EndLog(p.Error.CommandId, p.Error.Message)
	}
}

func (s *Server) markDisconnected(worker *models.WorkerNode) {
	worker.MarkDisconnected()
	s.db.Model(worker).Update("status", models.WorkerStatusDisconnected)
	s.bus.Publish(eventbus.Event{
		Type:  eventbus.EventWorkerUpdated,
		Topic: eventbus.TopicWorkers,
		Payload: eventbus.WorkerUpdatedPayload{
			ID:     worker.ID,
			Name:   worker.Name,
			Status: string(models.WorkerStatusDisconnected),
		},
	})
}

// ── TLS ───────────────────────────────────────────────────────────────────────

func (s *Server) buildTLSConfig() (*tls.Config, error) {
	caCertPEM, err := s.caService.GetCACertPEM()
	if err != nil {
		return nil, fmt.Errorf("get CA cert: %w", err)
	}

	getCert := s.caService.PlaneCertificate(s.planeCertSANs())
	if _, err := getCert(nil); err != nil {
		return nil, err
	}

	certPool := x509.NewCertPool()
	if !certPool.AppendCertsFromPEM([]byte(caCertPEM)) {
		return nil, fmt.Errorf("parse CA cert")
	}

	return &tls.Config{
		GetCertificate:   getCert,
		ClientCAs:        certPool,
		ClientAuth:       tls.RequireAndVerifyClientCert,
		MinVersion:       tls.VersionTLS13,
		CurvePreferences: []tls.CurveID{tls.X25519MLKEM768},
	}, nil
}

// planeCertSANs collects the DNS names that go into the Plane certificate.
func (s *Server) planeCertSANs() []string {
	var dnsNames []string

	if instanceURL := os.Getenv("INSTANCE_URL"); instanceURL != "" {
		host := strings.TrimPrefix(instanceURL, "https://")
		host = strings.TrimPrefix(host, "http://")
		host = strings.TrimSuffix(host, "/")
		if host != "" {
			dnsNames = appendUnique(dnsNames, host)
		}
	}

	if baseDomain := os.Getenv("TRAEFIK_BASE_DOMAIN"); baseDomain != "" {
		dnsNames = appendUnique(dnsNames, "dashboard."+baseDomain)
	}

	return dnsNames
}

func appendUnique(list []string, v string) []string {
	for _, existing := range list {
		if existing == v {
			return list
		}
	}
	return append(list, v)
}

var hostName = regexp.MustCompile(`^[a-zA-Z0-9]([a-zA-Z0-9.-]{0,62}[a-zA-Z0-9])?$`)

// Address returns where the plane reaches a worker. given is what was set on
// the worker, local the address the worker reaches the plane from, and peer the
// one its connection comes from. A plane on a rootless runtime sees an address
// of its own network as peer, so hidden says to take local instead.
func Address(given, local, peer string, hidden bool) string {
	// It ends up in the address Traefik connects to.
	// A zone may hold any text.
	if ip, err := netip.ParseAddr(given); err == nil && ip.Zone() == "" || hostName.MatchString(given) {
		return given
	}
	ip, err := netip.ParseAddr(local)
	if hidden && err == nil && ip.Zone() == "" && !ip.IsLoopback() && !ip.IsUnspecified() && !ip.IsLinkLocalUnicast() {
		return local
	}
	return peer
}

// ── helpers ───────────────────────────────────────────────────────────────────

func workerIDFromContext(ctx context.Context) (string, error) {
	p, ok := peer.FromContext(ctx)
	if !ok {
		return "", fmt.Errorf("no peer info")
	}
	tlsInfo, ok := p.AuthInfo.(credentials.TLSInfo)
	if !ok {
		return "", fmt.Errorf("no TLS info")
	}
	if len(tlsInfo.State.PeerCertificates) == 0 {
		return "", fmt.Errorf("no client certificate")
	}
	cn := tlsInfo.State.PeerCertificates[0].Subject.CommonName
	const prefix = "tidefly-plane-worker-"
	if len(cn) <= len(prefix) {
		return "", fmt.Errorf("invalid cert CN: %s", cn)
	}
	return cn[len(prefix):], nil
}
