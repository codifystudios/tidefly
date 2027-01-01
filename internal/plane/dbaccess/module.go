package dbaccess

import (
	"context"
	"errors"
	"os"

	"go.uber.org/fx"
	"gorm.io/gorm"

	"github.com/codifystudios/tidefly/internal/plane/gateway"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/manifest"
	"github.com/codifystudios/tidefly/internal/plane/nodes"
	"github.com/codifystudios/tidefly/internal/plane/platform/ca"
	"github.com/codifystudios/tidefly/internal/plane/platform/config"
	"github.com/codifystudios/tidefly/internal/plane/platform/version"
)

// Module provides the database access to Fx.
func Module() fx.Option {
	return fx.Module("dbaccess",
		fx.Provide(
			func(db *gorm.DB, rt runtime.Runtime, cfg *config.Config, n *nodes.Nodes, certs *ca.Service) *Manager {
				o := options(rt, cfg)
				o.Worker = n.Runtime
				o.Link = func(serviceID, name string) func() (ca.Link, error) {
					return certs.ClientLink("gateway", serviceID, name)
				}
				return New(db, rt, o)
			},
			func(m *Manager) manifest.Databases { return m },
		),
		fx.Invoke(func(lc fx.Lifecycle, m *Manager) {
			ctx, cancel := context.WithCancel(context.Background())
			lc.Append(fx.Hook{
				OnStart: func(context.Context) error { go m.Run(ctx); return nil },
				OnStop:  func(context.Context) error { cancel(); return nil },
			})
		}),
	)
}

// options reads how this plane was installed. The variables are for running it
// outside its container.
func options(rt runtime.Runtime, cfg *config.Config) Options {
	env := func(name, fallback string) string {
		if v := os.Getenv(name); v != "" {
			return v
		}
		return fallback
	}
	o := Options{
		ACMEFile: ACMEFile(env("TIDEFLY_ACME_DIR", "/traefik"), cfg.Traefik.ACMEStaging),
		Plane:    env(gateway.EnvURL, "http://tidefly_backend:8181"),
		Image: func(ctx context.Context) (string, error) {
			if image := os.Getenv("TIDEFLY_GATEWAY_IMAGE"); image != "" {
				return image, nil
			}
			name := os.Getenv("TIDEFLY_CONTAINER_NAME")
			if name == "" {
				return "", errors.New("the plane does not run in a container")
			}
			self, err := rt.GetContainer(ctx, name)
			if err != nil {
				return "", err
			}
			return self.Image, nil
		},
		Build: version.Version,
	}
	if !cfg.Traefik.Enabled || cfg.IsDevelopment() {
		o.Unavailable = "databases can only be opened where Traefik gets certificates, not in development"
	}
	return o
}
