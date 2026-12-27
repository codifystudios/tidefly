# Development

## Prerequisites

- The toolchain in `.prototools`: Go, Node, pnpm, moon
- Docker or Podman, changes to the runtime are tested with both
- golangci-lint
- protoc with `protoc-gen-go` and `protoc-gen-go-grpc`, only for protocol changes

## First run

```sh
git clone https://github.com/codifystudios/tidefly
cd tidefly
pnpm install
moon run backend:setup
moon run backend:dev
moon run web:dev
```

The wizard writes `~/.local/share/tidefly-plane/.env.dev`, which `backend:dev` loads. The plane
listens on <http://localhost:8181>. Set `API_DOCS_ENABLED=true` for the API reference.

## Tasks

| Task | Does |
| --- | --- |
| `backend:dev` | plane with hot reload |
| `backend:dev-agent` | agent from source |
| `backend:test` | Go tests |
| `backend:lint` | golangci-lint |
| `backend:build` | all binaries into `bin/` |
| `backend:wire` | regenerate the wiring after changing providers |
| `backend:proto` | regenerate the protocol code |
| `web:check`, `web:lint`, `web:build` | dashboard |

Run one with `moon run <task>`.

## Tests

Go tests live under `tests/`. There are only a few yet; adding them is part of the
[roadmap](../ROADMAP.md). The rules are in the [style guide](style-guide.md#tests).
