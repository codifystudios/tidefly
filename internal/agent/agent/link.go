package agent

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/url"
	"os"
	"strconv"
	"time"

	"github.com/codifystudios/tidefly/internal/workerlink"
)

// serveWorkerLink lets the Traefik of the plane reach the containers of this
// server.
func (a *Agent) serveWorkerLink(ctx context.Context) {
	server := &workerlink.Server{
		Certificate: func() (tls.Certificate, error) {
			return tls.LoadX509KeyPair(a.cfg.Plane.CertFile, a.cfg.Plane.KeyFile)
		},
		Authority: a.authority,
		Allowed:   a.publishes,
	}
	var listen net.ListenConfig
	// The port may still be held, as by the agent this one replaces.
	for ctx.Err() == nil {
		l, err := listen.Listen(ctx, "tcp", ":"+strconv.Itoa(workerlink.Port))
		if err == nil {
			slog.Info("agent: accepting Traefik", "port", workerlink.Port)
			err = server.Serve(ctx, l)
		}
		if err == nil {
			return
		}
		slog.Error("agent: services of this server cannot be reached", "error", err)
		select {
		case <-ctx.Done():
		case <-time.After(a.cfg.Plane.RetryDelay):
		}
	}
}

// publishes says whether a container made by Tidefly has the port.
func (a *Agent) publishes(ctx context.Context, port int) bool {
	containers, err := a.rt.rt.ListContainers(ctx, true)
	if err != nil {
		slog.Warn("agent: list containers", "error", err)
		return false
	}
	for _, c := range containers {
		if c.Labels[workerlink.LabelHostPort] == strconv.Itoa(port) {
			return true
		}
	}
	return false
}

func (a *Agent) authority() (*x509.CertPool, error) {
	data, err := os.ReadFile(a.cfg.Plane.CAFile)
	if err != nil {
		return nil, err
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(data) {
		return nil, errors.New("no certificate in the CA file")
	}
	return pool, nil
}

// planeURL is the HTTP address of the plane. Registration and renewal answer
// with a private key, so only HTTPS does, apart from a plane on this host.
func (a *Agent) planeURL() (string, error) {
	address := grpcToHTTP(a.cfg.Plane.Endpoint)
	u, err := url.Parse(address)
	if err != nil {
		return "", fmt.Errorf("plane address %q: %w", address, err)
	}
	ip := net.ParseIP(u.Hostname())
	local := u.Hostname() == "localhost" || (ip != nil && ip.IsLoopback())
	if u.Scheme != "https" && (u.Scheme != "http" || !local) {
		return "", fmt.Errorf("plane address %q: only https is accepted", address)
	}
	return address, nil
}
