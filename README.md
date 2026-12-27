# Tidefly

Deploy and run containers on your own Docker or Podman hosts.

A control plane with a web dashboard, and an agent on every further server. Git repositories,
Compose files, Dockerfiles and images go in; Tidefly builds, routes them through Traefik and keeps
them running.

> **Alpha.** Interfaces and the database schema still change. Do not use it in production yet.

## Read next

| I want to … | Read |
| --- | --- |
| understand how the parts fit together | [docs/architecture.md](docs/architecture.md) |
| run it locally, write code, test | [docs/development.md](docs/development.md) |
| install and run it on a server | [docs/operations.md](docs/operations.md) |
| cut a release | [docs/releases.md](docs/releases.md) |
| see what comes next | [ROADMAP.md](ROADMAP.md) |
| contribute | [CONTRIBUTING.md](CONTRIBUTING.md) and the [style guide](docs/style-guide.md) |
| report a vulnerability | [SECURITY.md](SECURITY.md) |

## What is where

```
cmd/            tidefly-plane, tidefly-agent, tidefly-installer, healthcheck
internal/
  plane/        control plane
  agent/        worker agent
  installer/    setup wizard
  proto/        protocol between plane and agent
apps/web/       dashboard
deploy/         Dockerfiles and environment examples
scripts/        install scripts, protocol generator
docs/           this documentation
```

## Quick start

```sh
proto install && pnpm install
moon run backend:setup    # wizard: starts the services and writes .env.dev
moon run backend:dev      # plane on :8181
moon run web:dev          # dashboard
```

## License

[AGPL-3.0](LICENSE)
