// Command tidefly-openapi writes the OpenAPI document from the registered
// Huma routes without starting a database, container runtime or server.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/codifystudios/tidefly/internal/plane/auth"
	"github.com/codifystudios/tidefly/internal/plane/bootstrap"
	"github.com/codifystudios/tidefly/internal/plane/infra/ingress"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/nodes"
	"github.com/codifystudios/tidefly/internal/plane/platform/ca"
	"github.com/codifystudios/tidefly/internal/plane/platform/config"
	"github.com/codifystudios/tidefly/internal/plane/platform/eventbus"
	"github.com/codifystudios/tidefly/internal/plane/platform/logger"
	"github.com/codifystudios/tidefly/internal/plane/platform/metrics"
	"github.com/codifystudios/tidefly/internal/plane/secret"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
	"go.uber.org/fx"
	"gorm.io/gorm"
)

var check = flag.Bool("check", false, "fail if the committed OpenAPI document differs")

func main() {
	flag.Parse()
	if err := run(); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "openapi: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	cfg := bootstrap.HumaConfig()
	r := chi.NewRouter()
	api := humachi.New(r, cfg)
	log, err := logger.New(false, nil)
	if err != nil {
		return err
	}
	app := fx.New(
		fx.NopLogger,
		fx.Supply(
			eventbus.New(),
			metrics.New(),
			log,
			&config.Config{},
		),
		fx.Provide(
			func() *ca.Service { return nil },
			func() *secret.Store { return nil },
			func() runtime.Runtime { return nil },
			func() ingress.Adapter { return nil },
			func() *river.Client[pgx.Tx] { return nil },
			func() *nodes.Nodes { return nil },
			func() *gorm.DB { return &gorm.DB{} },
		),
		bootstrap.Features(),
		fx.Invoke(func(features bootstrap.FeatureRoutes) {
			bootstrap.Register(api, r, auth.NewJWTService("0123456789012345678901234567890123"), features.Routes)
		}),
	)
	if err := app.Err(); err != nil {
		return fmt.Errorf("build routes: %w", err)
	}

	doc, err := json.MarshalIndent(api.OpenAPI(), "", "  ")
	if err != nil {
		return err
	}
	doc = append(doc, '\n')

	const path = "docs/openapi.json"
	if *check {
		current, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("read %s: %w", path, err)
		}
		if string(current) != string(doc) {
			return fmt.Errorf("%s is out of date; run go run ./cmd/tidefly-openapi", path)
		}
		fmt.Println("OpenAPI document is up to date")
		return nil
	}
	if err := os.WriteFile(path, doc, 0o644); err != nil {
		return err
	}
	fmt.Printf("wrote %s (%d bytes, %d paths)\n", path, len(doc), len(api.OpenAPI().Paths))
	return nil
}
