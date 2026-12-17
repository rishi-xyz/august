# Local development

> **TL;DR:** install Go, Node, pnpm and Docker, then run `scripts/setup.sh` and `make services-up`. Every other tool is pinned inside the repo ([repo structure](../03-architecture/repo-structure.md#rules-for-this-layout)).

## Prerequisites
| Tool | Version | Notes |
|---|---|---|
| Go | 1.26+ (dev machine: 1.27) | Go tools pinned with `tool` directives in `go.mod` |
| Node | 22 LTS+ (dev machine: 26) | |
| pnpm | 10+ | Workspace manager |
| Docker + Compose | 27+ / v2+ | Local services and the `docker` sandbox provider |
| gVisor `runsc` | optional locally | Without it, the sandbox uses `runc` and logs a warning |

## First time
```sh
scripts/setup.sh        # prerequisites check, git hooks (R6), pnpm install, pinned Go tools, test browser
make services-up        # creates .env if missing, starts Postgres, SeaweedFS (S3), Mailpit
make migrate            # applies database migrations (api and worker refuse an older schema)

```

## Daily commands (Makefile, checklist 1.1)
| Command | Does |
|---|---|
| `make services-up` | Create `.env` if missing, start local services, wait until healthy, create the artifacts bucket |
| `make migrate` | Apply pending database migrations to the local Postgres ([ADR-0008](../decisions/0008-migrations-goose.md)) |
| `make services-down` | Stop local services, keep their data |
| `make services-reset` | Stop local services and delete their data volumes |
| `make dev` | Phase 2: services plus api, worker and web with live reload (not written yet) |
| `make check` | Format check, lint, type check, code-index check, link check: what pre-commit and CI run |
| `make test` | Go + TS unit and integration tests. The agent's tests drive a real headless Chromium, installed by `make browsers` (run by `make test` and setup; a no-op once installed) |
| `make gen` | Regenerate code: OpenAPI → Go/TS, sqlc, JSON Schema for `august.yml` |
| `make index` | Regenerate the code index ([R1](../rules/workflow/code-index.md)) |
| `scripts/commit.sh "…"` | Commit after each task ([R6](../rules/workflow/commits.md)) |

## Local services (`deploy/compose/docker-compose.yml`)
| Service | Port | Purpose |
|---|---|---|
| Postgres 18 (`postgres:18.7-alpine`) | 5432 | App DB + River queue |
| SeaweedFS (`chrislusf/seaweedfs:4.57`) | 8333 (S3 API) | S3-compatible artifact storage; bucket `august-artifacts` |
| Mailpit (`axllent/mailpit:v1.35.0`) | 1025 (SMTP) / 8025 (UI) | Magic-link and invite emails |
| API / worker / web | 8080 / – / 3000 | Started by `make dev` (phase 2), not by compose |
| API / worker ops | 9091 / 9092 | Internal `/livez`, `/readyz`, `/metrics` ([observability](observability.md#ops-endpoints-api-and-worker)); the worker needs `AUGUST_OPS_ADDR=127.0.0.1:9092` beside the api |

Every port binds to `127.0.0.1` only. Data lives in the named volumes `august_postgres` and `august_seaweedfs`; `make services-reset` deletes them.

**Why SeaweedFS, not MinIO:** MinIO's community edition is archived upstream and no longer publishes official images, so it would stop getting fixes. SeaweedFS speaks the S3 API, which is all the app uses. Production uses real S3 or GCS, so nothing outside local dev depends on this choice.

## Configuration
`.env.example` (committed) is the single source for local service values: every variable, each with a throwaway local default. Backend process settings (`AUGUST_ENV`, `AUGUST_OPS_ADDR`, …) have their defaults in `backend/internal/config` and are listed there only by name. `make env` (also run by `make services-up`) copies it to `.env` (gitignored) only if `.env` is missing, so local edits are never overwritten. When `.env.example` gains a variable, copy it into `.env` by hand or delete `.env` and rerun `make env`.

- Compose reads `.env` through `--env-file`; a missing variable fails fast (`${VAR:?}`).
- Shells load it with `set -a; . ./.env; set +a`. Derived values such as `AUGUST_DATABASE_URL` are built from the parts with `${…}`, which both compose and the shell expand.
- GitHub is optional locally. Magic links work without it.
  - **Sign-in with GitHub:** create a GitHub App as in [github-integration](../03-architecture/github-integration.md#creating-the-github-app), with callback URLs on `http://localhost:3000`. Set its client ID and secret.
  - **Connecting repositories:** also set the App variables, and keep the `.pem` outside the repo, e.g. `~/.config/august/github-app.pem`. GitHub must reach the webhook URL. Use a tunnel such as `gh webhook forward` or smee.io; no tunnel is committed or required.
- The SeaweedFS S3 identity file is generated inside the container from `AUGUST_S3_ACCESS_KEY` / `AUGUST_S3_SECRET_KEY`, so credentials are not repeated in a second file.
