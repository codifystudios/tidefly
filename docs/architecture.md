# Architecture

```
browser ── HTTP, WebSocket ──► plane ──► PostgreSQL
                                 │  └──► Docker or Podman on the same host
                                 │
                                 ◄── gRPC with mTLS ── agent ──► Docker on a worker
Traefik ── polls its routes ───► plane
```

## Parts

| Part | Does |
| --- | --- |
| Plane | HTTP API, jobs, reconciler, certificate authority for agents, gRPC server |
| Agent | connects outwards to the plane, runs its commands, reports heartbeats |
| Installer | terminal wizard that writes the configuration and starts the services |
| Dashboard | SvelteKit app in `apps/web` |

The protocol between plane and agent is defined in `internal/proto/agent.proto`.

## Data

PostgreSQL is the only store: state, audit log, refresh tokens and the River job queue. The schema
is created on startup by GORM.

## Stack

| For | Today | Planned |
| --- | --- | --- |
| Wiring | Uber Fx | one `fx.Module` per feature |
| HTTP and OpenAPI | Huma on chi | unchanged |
| Database | GORM, AutoMigrate | go-jet on pgx, SQL migrations |
| Jobs | River | unchanged |
| Podman | own HTTP client | [podkit](https://github.com/codifystudios/podkit) |
| Dashboard | SvelteKit | React, Refine, shadcn/ui |
| Command line | plain arguments | Cobra |
| Agent certificates | RSA | ML-DSA |

The steps are in the [roadmap](../ROADMAP.md).

## Plane packages

One package per feature below `internal/plane/`. Shared code sits in `platform/`, adapters for
outside systems in `infra/`. `platform/` imports no feature. New code follows the
[style guide](style-guide.md).

## Related projects

Tidefly works on its own. [swellfin](https://github.com/codifystudios/swellfin) is planned as an
optional replacement for the built-in Git integration.
