# Local development

> **TL;DR:** install Go, Node, pnpm and Docker, then run `scripts/setup.sh` and `make dev`. Every other tool is pinned inside the repo ([repo structure](../03-architecture/repo-structure.md#rules-for-this-layout)).

## Prerequisites
| Tool | Version | Notes |
|---|---|---|
| Go | 1.25+ (dev machine: 1.27) | Go tools pinned with `tool` directives in `go.mod` |
| Node | 22 LTS+ (dev machine: 26) | |
| pnpm | 10+ | Workspace manager |
| Docker + Compose | 27+ / v2+ | Local services and the `docker` sandbox provider |
| gVisor `runsc` | optional locally | Without it, the sandbox uses `runc` and logs a warning |

## First time
```sh
scripts/setup.sh        # git hooks (R6), later: toolchain check + pnpm install + go mod download
make dev                # compose up (Postgres, MinIO, Mailpit) + api + worker + web with reload
```

## Daily commands (Makefile, checklist 1.1)
| Command | Does |
|---|---|
| `make dev` | Run everything locally with live reload |
| `make check` | Format check, lint, type check, code-index check, link check: what pre-commit and CI run |
| `make test` | Go + TS unit and integration tests |
| `make gen` | Regenerate code: OpenAPI → Go/TS, sqlc, JSON Schema for `august.yml` |
| `make index` | Regenerate the code index ([R1](../rules/workflow/code-index.md)) |
| `scripts/commit.sh "…"` | Commit after each task ([R6](../rules/workflow/commits.md)) |

## Local services (`deploy/compose/docker-compose.yml`)
| Service | Port | Purpose |
|---|---|---|
| Postgres 16 | 5432 | App DB + River queue |
| MinIO | 9000 / 9001 (console) | S3-compatible artifact storage |
| Mailpit | 1025 (SMTP) / 8025 (UI) | Magic-link and invite emails |
| API / worker / web | 8080 / – / 3000 | Started by `make dev`, not by compose |

Config comes from `.env` (gitignored), with `.env.example` committed and listing every variable with a safe local default.
