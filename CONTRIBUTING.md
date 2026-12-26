# Contributing to Tidefly Plane

Thanks for your interest in contributing!

## Getting Started

### Prerequisites

- The toolchain pinned in `.prototools` (Go, Node, pnpm, moon)
- Docker and Podman, test with both
- golangci-lint
- protoc with `protoc-gen-go` and `protoc-gen-go-grpc`, only for protocol changes

### Setup
```bash
git clone https://github.com/codifystudios/tidefly
cd tidefly
pnpm install
moon run backend:setup   # installer: starts services, writes the dev environment
moon run backend:dev     # plane with hot reload
moon run web:dev         # dashboard
```

## Development Workflow
```bash
moon run backend:wire    # after changing providers
moon run :test
moon run :lint
moon run :build
```

### Modifying the Agent Protocol

After changing `internal/proto/agent.proto`, run `moon run backend:proto` and commit the generated files.

## Project Structure
```
cmd/                 tidefly-plane, tidefly-agent, tidefly-installer, healthcheck
internal/plane/      control plane
internal/agent/      worker node agent
internal/installer/  setup wizard
internal/proto/      plane and agent protocol
apps/web/            SvelteKit dashboard
deploy/              Dockerfiles and environment examples
```

## Code Style

- Follow standard Go conventions (`gofmt`, `goimports`)
- Handlers stay thin — business logic belongs in services
- Echo v5 patterns: `c *echo.Context` (pointer), `c.Param()`, `middleware.UserFromContext(c)`
- Huma routes use `shared.Op(id, method, path, summary, tag, mw...)` — never inline `huma.Operation` unless you need `DefaultStatus`
- All new endpoints need an entry in the audit log
- No CGO — all code must compile with `CGO_ENABLED=0`

## Pull Requests

- Branch from `develop`, not `main`
- Keep PRs focused — one feature or fix per PR
- Add tests for new functionality where possible
- Update `changelog.md` under `[Unreleased]`

## Reporting Security Issues

Please do **not** open a public issue for security vulnerabilities.  
Use [GitHub Private Security Advisories](https://github.com/codifystudios/tidefly/security/advisories/new) instead.
