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

`backend:setup` asks for the first administrator, starts Postgres and Traefik and waits until you
run `backend:dev` in a second terminal. It writes `~/.local/share/tidefly-plane/.env.dev`, which
`backend:dev` loads; a later run keeps it. The plane
listens on <http://localhost:8181>. The API reference is at `/docs` for signed-in users and can be switched off in the settings.

## Tasks

| Task | Does |
| --- | --- |
| `backend:dev` | plane with hot reload |
| `backend:dev-agent` | agent from source |
| `backend:test` | Go tests |
| `backend:lint` | golangci-lint |
| `backend:build` | all binaries into `bin/`, the plane with the dashboard |
| `backend:proto` | regenerate the protocol code |
| `web:check`, `web:lint`, `web:build` | dashboard |

Run one with `moon run <task>`.

## Runtime tests

The tests that need a container runtime are skipped unless `TEST_RUNTIME` names one. They create
and remove containers, images and networks whose names start with `vt-`.

```sh
TEST_RUNTIME=docker go test ./tests/plane/runtime ./tests/agent ./tests/plane/selfupdate
TEST_RUNTIME=podman go test ./tests/plane/runtime ./tests/agent ./tests/plane/selfupdate
```

`TEST_RUNTIME_REMOTE=1` runs the runtime contract over the calls a plane sends to a worker.
`scripts/test-podman.sh v5.8` (also `v6.2`, `-rootless`) and `scripts/test-docker-rootless.sh` run
them against other versions inside a privileged container. CI runs all of them.

## Dashboard

The tests of the dashboard are in `apps/web/tests`. They mount components and
answer their requests, without a running plane:

```bash
pnpm --filter web run test
```

## API changes

The dashboard takes its request and response types from the API description.
After a change to a route or to a type it sends or reads, write both files and
commit them; CI fails on an old one:

```bash
go run ./cmd/tidefly-openapi
pnpm --filter web run generate
```

## Database changes

The schema changes only through [goose](https://github.com/pressly/goose) migrations in
`internal/plane/infra/database/migrations`, which the plane applies when it starts. To change a
model, add the next numbered file, such as `00002_service_note.sql`:

```sql
-- +goose Up
ALTER TABLE services ADD COLUMN note text;
```

List a new model in `models.All`. A released migration is never edited, and there are no down
migrations. The test in `tests/plane/database` fails when the migrations and the models differ.

## Tests

Go tests live under `tests/`. Tests that need a database are skipped unless `TEST_DATABASE_URL` points to a
Postgres database whose user may create databases. The rules are in the
[style guide](style-guide.md#tests).
