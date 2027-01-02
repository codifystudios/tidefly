<p align="center">
  <img src="docs/assets/tidefly.svg" alt="Tidefly" width="420" />
</p>

<h1 align="center">Tidefly</h1>

<p align="center">
  Deploy and run containers on your own Docker or Podman servers.
</p>

<p align="center">
  <a href="https://github.com/codifystudios/tidefly/actions/workflows/ci.yaml"><img src="https://github.com/codifystudios/tidefly/actions/workflows/ci.yaml/badge.svg?branch=main" alt="CI" /></a>
  <a href="https://pkg.go.dev/github.com/codifystudios/tidefly"><img src="https://pkg.go.dev/badge/github.com/codifystudios/tidefly.svg" alt="Go Reference" /></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-AGPL--3.0-blue.svg" alt="AGPL-3.0" /></a>
</p>

<p align="center">
  <a href="docs/installation.md">Installation</a> ·
  <a href="docs/operations.md">Operations</a> ·
  <a href="docs/development.md">Development</a> ·
  <a href="ROADMAP.md">Roadmap</a> ·
  <a href="https://github.com/codifystudios/tidefly/issues">Issues</a> ·
  <a href="CONTRIBUTING.md">Contributing</a>
</p>

> **Status:** alpha. Interfaces and the database schema still change. Do not use it
> in production.

A control plane with a web dashboard, and an agent on every further server. Git repositories,
Compose files, Dockerfiles and images go in; Tidefly builds them, routes them through Traefik and
keeps them running.

## What it does

- **Deploys** from a Git repository, a Compose file, a Dockerfile or an image, with rolling,
  recreate or blue-green updates.
- **Several servers:** workers connect outwards to the plane over mTLS with post-quantum keys. All
  services of a project run on one server, in a network of their own.
- **Keeps things running:** health checks, restarts, and autoscaling by CPU or memory.
- **Docker and Podman**, rootful and rootless.
- **Around it:** routing and TLS through Traefik, Git integrations and webhooks, volumes, database
  backups to S3, notifications and an audit log.

## Install

On a Linux server with a domain that points to it:

```sh
curl -fsSL https://raw.githubusercontent.com/codifystudios/tidefly/main/scripts/install.sh | sudo bash
sudo tidefly-installer
```

[docs/installation.md](docs/installation.md) lists what it needs: DNS records, ports and the runtime.

## Built with

Go, PostgreSQL, River, Huma, Traefik, [podkit](https://github.com/codifystudios/podkit) and a
React dashboard built on Refine.

## Run it from source

```sh
proto install && pnpm install
moon run backend:setup    # starts Postgres and Traefik and writes .env.dev
moon run backend:dev      # plane on :8181
moon run web:dev          # dashboard
```

[docs/development.md](docs/development.md) has the details, [docs/architecture.md](docs/architecture.md)
shows how the parts fit together.

## Contributing

Help is welcome. Issues labelled
[good first issue](https://github.com/codifystudios/tidefly/labels/good%20first%20issue) are a good
place to start, [CONTRIBUTING.md](CONTRIBUTING.md) says how. Report vulnerabilities as described in
[SECURITY.md](SECURITY.md).

## License

[AGPL-3.0](LICENSE). Tidefly is an independent project, not affiliated with or endorsed by Docker or the
Podman project.

---

<p align="center">
  Made with ❤️ by <a href="https://github.com/codifystudios">codifystudios</a>
</p>
