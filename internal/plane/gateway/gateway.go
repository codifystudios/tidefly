// Package gateway lets clients of MySQL and MariaDB reach one database over TLS.
// Their protocol starts TLS only after the server has spoken, so no proxy for
// TLS can stand in front of them.
package gateway

import (
	"context"
	"crypto/tls"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"net/netip"
	"sync"
	"time"
)

// The states a gateway reports about its database.
const (
	StateOK    = "ok"
	StateDown  = "down"
	StateNoTLS = "no-tls"
)

const (
	clientSSL = 0x800
	// An SSL request has 32 bytes after its header.
	requestSize  = 36
	maxGreeting  = 4096
	errorPacket  = 0xff
	handshakeFor = 10 * time.Second
	// Below what the database takes by default, 151, so that a flood leaves
	// room for the applications that reach it directly.
	maxConns   = 100
	maxPerHost = 20
)

// Config is what a gateway serves. Without one it refuses everybody.
type Config struct {
	Cert    string   `json:"cert"`
	Key     string   `json:"key"`
	Backend string   `json:"backend"`
	Allow   []string `json:"allow,omitempty"`
}

type settings struct {
	backend string
	allow   []netip.Prefix
	tls     *tls.Config
}

// Gateway passes connections to the database of its Config.
type Gateway struct {
	mu    sync.Mutex
	now   *settings
	open  map[net.Conn]netip.Addr
	hosts map[netip.Addr]int
}

func New() *Gateway {
	return &Gateway{open: map[net.Conn]netip.Addr{}, hosts: map[netip.Addr]int{}}
}

// Apply replaces what is served and closes the connections that are not allowed
// any more. Nil closes all of them.
func (g *Gateway) Apply(c *Config) error {
	var next *settings
	if c != nil {
		cert, err := tls.X509KeyPair([]byte(c.Cert), []byte(c.Key))
		if err != nil {
			return err
		}
		next = &settings{backend: c.Backend, tls: &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12}}
		for _, entry := range c.Allow {
			p, err := netip.ParsePrefix(entry)
			if err != nil {
				return err
			}
			next.allow = append(next.allow, p)
		}
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.now = next
	for conn, from := range g.open {
		if !next.admits(from) {
			_ = conn.Close()
		}
	}
	return nil
}

func (s *settings) admits(from netip.Addr) bool {
	if s == nil {
		return false
	}
	if len(s.allow) == 0 {
		return true
	}
	for _, p := range s.allow {
		if p.Contains(from) {
			return true
		}
	}
	return false
}

// enter counts a connection in, before anything of the database is taken.
func (g *Gateway) enter(conn net.Conn) (*settings, netip.Addr, bool) {
	at, err := netip.ParseAddrPort(conn.RemoteAddr().String())
	if err != nil {
		return nil, netip.Addr{}, false
	}
	from := at.Addr().Unmap()
	g.mu.Lock()
	defer g.mu.Unlock()
	if !g.now.admits(from) || len(g.open) >= maxConns || g.hosts[from] >= maxPerHost {
		return nil, from, false
	}
	g.open[conn] = from
	g.hosts[from]++
	return g.now, from, true
}

func (g *Gateway) leave(conn net.Conn, from netip.Addr) {
	g.mu.Lock()
	defer g.mu.Unlock()
	delete(g.open, conn)
	if g.hosts[from]--; g.hosts[from] == 0 {
		delete(g.hosts, from)
	}
}

// Serve takes connections from the listener until it is closed.
func (g *Gateway) Serve(ctx context.Context, l net.Listener) error {
	for {
		conn, err := l.Accept()
		if errors.Is(err, net.ErrClosed) {
			return nil
		}
		if err != nil {
			// Out of file descriptors, for example: later it may work again.
			time.Sleep(100 * time.Millisecond)
			continue
		}
		go g.handle(ctx, conn)
	}
}

func (g *Gateway) handle(ctx context.Context, client net.Conn) {
	defer func() { _ = client.Close() }()
	s, from, ok := g.enter(client)
	if !ok {
		return
	}
	defer g.leave(client, from)

	ctx, cancel := context.WithTimeout(ctx, handshakeFor)
	defer cancel()
	if err := client.SetDeadline(time.Now().Add(handshakeFor)); err != nil {
		return
	}
	server, greeting, err := dial(ctx, s.backend)
	if err != nil {
		return
	}
	defer func() { _ = server.Close() }()
	if _, err := client.Write(greeting); err != nil || greeting[4] == errorPacket {
		return
	}
	// Only a request for TLS goes on, read to the byte: nothing sent in the
	// clear may slip into the encrypted session.
	request, err := readPacket(client, requestSize-4)
	if err != nil || len(request) != requestSize || binary.LittleEndian.Uint16(request[4:])&clientSSL == 0 {
		return
	}
	if _, err := server.Write(request); err != nil {
		return
	}
	down := tls.Server(client, s.tls)
	if err := down.HandshakeContext(ctx); err != nil {
		return
	}
	// The certificate of the database is its own. The connection stays on the
	// network of the database, where nothing checked it before either.
	up := tls.Client(server, &tls.Config{InsecureSkipVerify: true}) //nolint:gosec // see above
	if err := up.HandshakeContext(ctx); err != nil {
		return
	}
	if err := client.SetDeadline(time.Time{}); err != nil {
		return
	}
	if err := server.SetDeadline(time.Time{}); err != nil {
		return
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = io.Copy(up, down)
		_ = server.Close()
	}()
	_, _ = io.Copy(down, up)
	_ = client.Close()
	<-done
}

// dial connects to the database and reads its greeting.
func dial(ctx context.Context, backend string) (net.Conn, []byte, error) {
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", backend)
	if err != nil {
		return nil, nil, err
	}
	deadline, _ := ctx.Deadline()
	var greeting []byte
	if err = conn.SetDeadline(deadline); err == nil {
		greeting, err = readPacket(conn, maxGreeting)
	}
	if err == nil && len(greeting) < 5 {
		err = errors.New("not a greeting")
	}
	if err != nil {
		_ = conn.Close()
		return nil, nil, err
	}
	return conn, greeting, nil
}

// readPacket reads one packet with its header and nothing beyond.
func readPacket(r io.Reader, limit int) ([]byte, error) {
	head := make([]byte, 4)
	if _, err := io.ReadFull(r, head); err != nil {
		return nil, err
	}
	n := int(head[0]) | int(head[1])<<8 | int(head[2])<<16
	if n > limit {
		return nil, errors.New("packet too long")
	}
	p := make([]byte, len(head)+n)
	copy(p, head)
	_, err := io.ReadFull(r, p[len(head):])
	return p, err
}

// Probe tells whether the database answers and offers TLS.
func Probe(ctx context.Context, backend string) string {
	ctx, cancel := context.WithTimeout(ctx, handshakeFor)
	defer cancel()
	conn, greeting, err := dial(ctx, backend)
	if err != nil {
		return StateDown
	}
	_ = conn.Close()
	// Protocol version, server version up to a zero, thread id, first part of
	// the nonce and a filler come before the capabilities.
	for i := 5; i < len(greeting); i++ {
		if greeting[i] != 0 {
			continue
		}
		at := i + 1 + 4 + 8 + 1
		if greeting[4] != errorPacket && at+2 <= len(greeting) {
			if binary.LittleEndian.Uint16(greeting[at:])&clientSSL != 0 {
				return StateOK
			}
			return StateNoTLS
		}
		break
	}
	return StateDown
}
