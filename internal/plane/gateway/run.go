package gateway

import (
	"context"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"reflect"
	"time"
)

// Flag makes the plane binary a gateway instead of serving.
const Flag = "--db-gateway"

// What the plane gives a gateway it starts.
const (
	EnvURL   = "TIDEFLY_GATEWAY_URL"
	EnvToken = "TIDEFLY_GATEWAY_TOKEN"
	// Path is where a gateway asks the plane for its Config.
	Path        = "/api/v1/internal/gateway"
	TokenHeader = "X-Tidefly-Token"
)

// Port is where a gateway listens in its container.
const Port = "3307"

const pollEvery = 5 * time.Second

// A database that was fine is looked at every sixth poll only: each look leaves
// a warning in its log.
const probeAfter = 6

var errGone = errors.New("the plane does not know this gateway")

// Run serves until ctx ends, with the Config the plane gives it.
func Run(ctx context.Context) error {
	l, err := (&net.ListenConfig{}).Listen(ctx, "tcp", ":"+Port)
	if err != nil {
		return err
	}
	g := New()
	go g.Follow(ctx, os.Getenv(EnvURL), os.Getenv(EnvToken), pollEvery)
	stop := context.AfterFunc(ctx, func() { _ = l.Close() })
	defer stop()
	return g.Serve(ctx, l)
}

// Follow asks the plane again and again. While it does not answer, the last
// Config stays, so that databases stay reachable during an update.
func (g *Gateway) Follow(ctx context.Context, plane, token string, every time.Duration) {
	var last *Config
	state := ""
	polls := 0
	for {
		c, err := fetch(ctx, plane, token, state)
		switch {
		case errors.Is(err, errGone):
			c, err = nil, nil
			fallthrough
		case err == nil:
			if !reflect.DeepEqual(c, last) {
				if err = g.Apply(c); err == nil {
					last, polls = c, 0
				}
			}
		}
		if err != nil {
			slog.Warn("gateway", "error", err)
		}
		if last != nil && (g.doubt.Swap(false) || state != StateOK || polls%probeAfter == 0) {
			var cert []byte
			if block, _ := pem.Decode([]byte(last.BackendCert)); block != nil {
				cert = block.Bytes
			}
			state = Probe(ctx, last.Backend, cert)
		}
		polls++
		wait := every
		// Something is wrong: ask again soon, the plane may know better.
		if last != nil && state != StateOK {
			wait = every / 4
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

func fetch(ctx context.Context, plane, token, state string) (*Config, error) {
	ctx, cancel := context.WithTimeout(ctx, handshakeFor)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, plane+Path+"?state="+url.QueryEscape(state), http.NoBody)
	if err != nil {
		return nil, err
	}
	req.Header.Set(TokenHeader, token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	switch resp.StatusCode {
	case http.StatusOK:
		var c Config
		if err := json.NewDecoder(resp.Body).Decode(&c); err != nil {
			return nil, err
		}
		return &c, nil
	case http.StatusNotFound:
		return nil, errGone
	}
	return nil, fmt.Errorf("the plane answered %s", resp.Status)
}
