# Style guide

Go code follows the [Uber Go Style Guide](https://github.com/uber-go/guide). This page lists what
we add to it. It applies to every codifystudios project; the stack section applies to
applications, not to libraries.

Existing code that predates a rule is brought in line when it is touched, see the
[roadmap](../ROADMAP.md).

## Layout

```
cmd/<binary>/           main only: flags, wiring, exit
internal/app/           puts a process together
internal/modules/<x>/   business logic, one package per feature
internal/integrations/  clients of outside services, no business logic
internal/platform/      what every module uses
tests/                  all Go tests
```

Imports point one way: `cmd → app → modules → integrations → platform`.

A module starts with these files and grows subpackages only when it has to:

| File | Holds | May import |
| --- | --- | --- |
| `<x>.go` | types and the interfaces the module needs | standard library |
| `service.go` | use cases | the above, never HTTP, database queries or a container engine |
| `store.go` | database queries | database packages |
| `handler.go` | routes, input and output | Huma |
| `module.go` | what the module provides | Fx |

## Size

- A file has at most 500 lines, tests included.
- A folder has at most 8 non-test Go files. Split by topic, not by layer name.
- Generated code is exempt from both.

## Go

- Short names where the scope is short. No stutter: `deploy.Service`, not `deploy.DeployService`.
- No `init`, no `panic`, no mutable package globals. Only `main` exits.
- Accept interfaces where you use them, keep them small, return concrete types.
- `context.Context` is the first argument of everything that does I/O.
- Wrap errors with what you tried: `fmt.Errorf("pull image %s: %w", ref, err)`. At the API
  boundary, map them to stable error codes.
- Log with `log/slog`, key and value, never secrets.

## Comments

- Godoc on exported names, one or two lines.
- Inside functions, say why, not what. No section banners, no narration.

## Tests

- Go tests live under `tests/`, mirroring the package they test.
- Table tests where there is more than one case.
- Databases are real (Postgres in a container), outside services are stand-ins.
- Measure with `-coverpkg=./internal/...`. Target: 80 % of the business logic.
- A bug fix comes with a test that failed before.

## Security

Secrets have to hold up against a future quantum computer.

| Use | Rule |
| --- | --- |
| Session, API and enrollment tokens | 32 random bytes from `crypto/rand`; store only a SHA-256 hash, show once |
| Signed tokens within one service | HMAC-SHA-256 or SHA-512, key of at least 32 random bytes |
| Signatures and certificates between parties | ML-DSA-65 (`crypto/mldsa`) |
| Key exchange | TLS 1.3 with `X25519MLKEM768`; between our own processes, nothing else |
| Encryption at rest | AES-256-GCM, a fresh nonce per message |
| Keys from one secret | HKDF, one label per purpose; never pad or cut a string |
| Passwords | Argon2id |

- No new RSA, ECDSA or Ed25519 keys. Where an outside party dictates the algorithm, such as an
  identity provider or a browser certificate authority, verify what they send and note why.
- A one-time token is checked and consumed in one statement.
- Credentials never go into job arguments, logs or error messages. Pass an ID and look them up.

## Command line

- Commands, flags and help with [Cobra](https://github.com/spf13/cobra).
- No full-screen interfaces: a command asks line by line for what its flags leave open.
- Every command also runs without a terminal, driven by flags.

## Applications

| For | Use |
| --- | --- |
| Wiring | Uber Fx, one `fx.Module` per feature, checked with `fx.ValidateApp` |
| HTTP and OpenAPI | Huma on chi |
| Database | GORM, versioned migrations in plain SQL, no AutoMigrate |
| Jobs and schedules | River |
| Cache, if one is needed | Valkey with `valkey-go` |
| Tasks and tool versions | moon and proto |

Libraries depend on the standard library where they can and are licensed Apache-2.0.

## Web

- The dashboard is React with Refine, react-router and shadcn.
- The API client is generated from the OpenAPI document, not written by hand.
- Vite+ builds, tests, lints, formats and type checks (`vp check`).
- One folder per feature in `src/features/<name>`, one file per page in `src/pages`. Shared code stays in `src/components`, `src/providers` and `src/lib`.
- The components in `src/components/ui` come from shadcn and are not edited by hand beyond the theme.
- The 500 line limit applies.

## Commits and pull requests

- One line, [Conventional Commits](https://www.conventionalcommits.org): `fix(deploy): retry image pull`.
- One topic per pull request, branched from `main`.
- No tool attribution and no generated filler in code, docs or messages.
