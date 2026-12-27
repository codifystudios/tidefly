# Roadmap

Each phase is a [milestone](https://github.com/codifystudios/tidefly/milestones) with its issues.

| Phase | Content | Done when |
| --- | --- | --- |
| 1 Foundation | repository, CI, first run of all parts | CI runs, the faults are filed |
| 2 Fixes and security | webhooks, stored credentials, dependencies, post-quantum keys | `govulncheck` is clean |
| 3 Tests | cover deploy, heal, autoscale, sign-in and webhooks, commit the API description | behaviour and API are pinned |
| 4 Wiring and cleanup | Uber Fx, Cobra, dead code | `fx.ValidateApp` passes in a test |
| 5 Architecture | modules per feature, go-jet, SQL migrations, size limits in CI | the rule check passes |
| 6 podkit | Podman through podkit in plane and agent | the own client is gone |
| 7 Dashboard | React, Refine, shadcn/ui next to the Svelte app | all pages replaced |
| 8 Release | coverage gate, docs, first alpha | 80 % of the business logic covered |
| 9 swellfin | optional Git provider from [swellfin](https://github.com/codifystudios/swellfin) | the installer offers it |

Phases 1 to 3 come first: fixes, tests and a committed API description. Phase 7 then runs alongside
phases 4 to 6.

Phase 9 needs a Git integration and a service API in swellfin first.
