<p align="center">
  <img src="https://raw.githubusercontent.com/tidefly-oss/.github/main/assets/tidefly_mascot.svg" width="320" alt="Tidefly" />
</p>

<p align="center">
  <strong>SvelteKit frontend for Tidefly — self-hosted container management platform.</strong>
</p>

<p align="center">
  <a href="https://github.com/codifystudios/tidefly/releases"><img src="https://img.shields.io/github/v/release/codifystudios/tidefly?include_prereleases&label=version&color=7c3aed" alt="Version" /></a>
  <a href="https://github.com/codifystudios/tidefly/blob/main/LICENSE">
  <img src="https://img.shields.io/badge/license-AGPLv3-06b6d4" alt="License" />
</a>
  <a href="https://github.com/codifystudios/tidefly/actions"><img src="https://img.shields.io/github/actions/workflow/status/codifystudios/tidefly/ci.yaml?branch=main&label=CI" alt="CI" /></a>
</p>

---

## Table of Contents

- [Stack](#stack)
- [Repositories](#repositories)
- [Getting Started](#getting-started)
- [Environment Variables](#environment-variables)
- [Contributing](#contributing)
- [Security](#security)
- [License](#license)

---

## Stack

- **SvelteKit** + Svelte 5 Runes
- **TanStack Query** — data fetching & caching
- **shadcn-svelte** — UI components
- **Tailwind CSS v4**
- **TypeScript**
- **pnpm**

---

## Repositories

| Repo                                                                  | Description                                            |
|-----------------------------------------------------------------------|--------------------------------------------------------|
| [tidefly-plane](https://github.com/codifystudios/tidefly)         | Go backend — API, deployment engine, worker management |
| [tidefly-agent](https://github.com/codifystudios/tidefly)         | Worker agent — runs on remote nodes, connects via mTLS |
| [tidefly-ui](https://github.com/codifystudios/tidefly)               | This repo — SvelteKit frontend                         |
| [tidefly-tui](https://github.com/codifystudios/tidefly)             | Bubble Tea setup wizard                                |
| [tidefly-templates](https://github.com/tidefly-oss/tidefly-templates) | Service deploy templates                               |
| [tidefly-docs](https://github.com/tidefly-oss/tidefly-docs)           | Documentation (coming soon)                            |

---

## Getting Started

### Prerequisites

- Node.js 24
- [pnpm](https://pnpm.io), version pinned in `.prototools`
- A running [tidefly-plane](https://github.com/codifystudios/tidefly) instance

---

<div align="center">

Built with ❤️ · [AGPLv3](https://github.com/codifystudios/tidefly/blob/main/LICENSE) · [Report a vulnerability](https://github.com/codifystudios/tidefly/security/advisories/new)

</div>
