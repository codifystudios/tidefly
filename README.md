# Tidefly

Container management platform for Docker and Podman.

| Path | Component |
| --- | --- |
| `cmd/tidefly-plane`, `internal/plane` | [Control plane](docs/plane.md) |
| `cmd/tidefly-agent`, `internal/agent` | [Worker node agent](docs/agent.md) |
| `cmd/tidefly-installer`, `internal/installer` | [Installer](docs/installer.md) |
| `apps/web` | [Dashboard](docs/web.md) |
| `internal/proto` | Plane and agent protocol |

## Development

Toolchain versions are pinned in `.prototools`.

```sh
pnpm install
moon run backend:dev
moon run web:dev
moon run :test :lint :build
```

## License

[AGPL-3.0](LICENSE)
