// Package workerlink is the way from the Traefik of the plane to the containers
// of a worker: TLS in both directions, ending in the agent. There is no
// unencrypted way.
package workerlink

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"strconv"
	"strings"
	"time"
)

const (
	// Port is where an agent accepts Traefik.
	Port = 7444
	// ClientName is the certificate name of Traefik, which an agent lets reach
	// every container. Every worker holds a certificate of the same authority,
	// so a valid one alone says nothing.
	ClientName = "tidefly-ingress"
	// gatewayName starts the certificate name of a database gateway, which
	// reaches the containers of its own service only.
	gatewayName = "tidefly-gateway-"
	// LabelHostPort records the port of a container on a worker.
	LabelHostPort = "tidefly.host-port"

	handshakeTimeout = 10 * time.Second
	retryDelay       = time.Second
)

// domain is the name space of a worker, known only inside Tidefly.
func domain(workerID string) string { return workerID + ".worker.tidefly" }

// CertName is what the certificate of a worker is issued for.
func CertName(workerID string) string { return "*." + domain(workerID) }

// ServerName is what Traefik asks a worker for to reach one of its ports.
func ServerName(workerID string, port int) string {
	return "p" + strconv.Itoa(port) + "." + domain(workerID)
}

// GatewayName is the certificate name of the gateway of a service.
func GatewayName(serviceID string) string { return gatewayName + serviceID }

// clientOf tells whom a certificate name stands for: Traefik, with no service,
// or the gateway of one.
func clientOf(name string) (serviceID string, ok bool) {
	if name == ClientName {
		return "", true
	}
	serviceID, ok = strings.CutPrefix(name, gatewayName)
	return serviceID, ok && serviceID != ""
}

func portOf(serverName string) (int, bool) {
	label, _, _ := strings.Cut(serverName, ".")
	number, ok := strings.CutPrefix(label, "p")
	port, err := strconv.Atoi(number)
	return port, ok && err == nil && port > 0 && port <= 65535
}

// Server passes the connections of Traefik and of database gateways on to containers, which listen on
// the loopback address only.
type Server struct {
	// Certificate and Authority are asked for every connection, so that a
	// renewed certificate needs no restart.
	Certificate func() (tls.Certificate, error)
	Authority   func() (*x509.CertPool, error)
	// Allowed says whether a container of Tidefly publishes the port, and with
	// a service ID, whether it is one of that service.
	Allowed func(ctx context.Context, port int, serviceID string) bool
}

// Serve accepts connections until the context ends or the listener is closed.
// A failure to accept one, such as too many open files, passes.
func (s *Server) Serve(ctx context.Context, l net.Listener) error {
	stop := context.AfterFunc(ctx, func() { _ = l.Close() })
	defer stop()
	for {
		conn, err := l.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			if errors.Is(err, net.ErrClosed) {
				return fmt.Errorf("accept: %w", err)
			}
			slog.Error("worker link: accept", "error", err)
			select {
			case <-ctx.Done():
				return nil
			case <-time.After(retryDelay):
			}
			continue
		}
		go func() {
			if err := s.handle(ctx, conn); err != nil {
				slog.Warn("worker link: connection refused", "from", conn.RemoteAddr(), "error", err)
			}
		}()
	}
}

func known(name string) bool {
	_, ok := clientOf(name)
	return ok
}

func (s *Server) config() (*tls.Config, error) {
	cert, err := s.Certificate()
	if err != nil {
		return nil, fmt.Errorf("load certificate: %w", err)
	}
	authority, err := s.Authority()
	if err != nil {
		return nil, fmt.Errorf("load authority: %w", err)
	}
	// No protocol is offered: the bytes go to the container as they are, so
	// Traefik has to speak what the container speaks.
	return &tls.Config{
		MinVersion:       tls.VersionTLS13,
		CurvePreferences: []tls.CurveID{tls.X25519MLKEM768},
		Certificates:     []tls.Certificate{cert},
		ClientAuth:       tls.RequireAndVerifyClientCert,
		ClientCAs:        authority,
		VerifyConnection: func(state tls.ConnectionState) error {
			if name := state.PeerCertificates[0].Subject.CommonName; !known(name) {
				return fmt.Errorf("client %q is neither Traefik nor a gateway", name)
			}
			return nil
		},
	}, nil
}

func (s *Server) handle(ctx context.Context, raw net.Conn) error {
	defer func() { _ = raw.Close() }()
	config, err := s.config()
	if err != nil {
		return err
	}
	conn := tls.Server(raw, config)
	handshake, cancel := context.WithTimeout(ctx, handshakeTimeout)
	defer cancel()
	if err := conn.HandshakeContext(handshake); err != nil {
		return fmt.Errorf("handshake: %w", err)
	}
	port, ok := portOf(conn.ConnectionState().ServerName)
	serviceID, _ := clientOf(conn.ConnectionState().PeerCertificates[0].Subject.CommonName)
	if !ok || !s.Allowed(ctx, port, serviceID) {
		return errors.New("no container behind " + conn.ConnectionState().ServerName)
	}
	var dialer net.Dialer
	backend, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err != nil {
		return fmt.Errorf("reach container: %w", err)
	}
	defer func() { _ = backend.Close() }()

	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = io.Copy(backend, conn)
		if tcp, ok := backend.(*net.TCPConn); ok {
			_ = tcp.CloseWrite()
		}
	}()
	_, _ = io.Copy(conn, backend)
	_ = conn.CloseWrite()
	<-done
	return nil
}
