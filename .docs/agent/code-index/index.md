# Code index

> **Read this before writing any function** (rule R1, [`rules/workflow/code-index.md`](../../rules/workflow/code-index.md)). If what you need exists, reuse or extend it. Update this file in the same commit as any function change. Once `scripts/code-index/` exists (checklist 1.7), this file is generated: don't edit it by hand.

Last updated: 2026-12-12 (checklist 1.5).

## Backend (Go, `backend/`)
### `internal/config`
| Name | Signature | Description | Defined in | Used by |
|---|---|---|---|---|
| `config.Load` | `(getenv func(string) string) (Config, error)` | Reads and validates control-plane config from the environment, with local defaults | `backend/internal/config/config.go` | `backend/cmd/api/main.go`, `backend/cmd/worker/main.go` |
| `config.withDefault` | `(v, def string) string` | Trimmed value, or the default when empty | `backend/internal/config/config.go` | `config.Load` |

### `internal/telemetry`
| Name | Signature | Description | Defined in | Used by |
|---|---|---|---|---|
| `telemetry.NewLogger` | `(w io.Writer, level slog.Level, service string) *slog.Logger` | JSON slog logger tagged with the service name | `backend/internal/telemetry/log.go` | `backend/cmd/api/main.go`, `backend/cmd/worker/main.go` |

### `internal/httpx`
| Name | Signature | Description | Defined in | Used by |
|---|---|---|---|---|
| `httpx.NewServer` | `(addr string, h http.Handler) *http.Server` | http.Server with conservative timeouts | `backend/internal/httpx/server.go` | `backend/cmd/api/main.go` |
| `httpx.Serve` | `(ctx, srv *http.Server, ln net.Listener, log *slog.Logger) error` | Serves until ctx is canceled, then shuts down gracefully | `backend/internal/httpx/server.go` | `backend/cmd/api/main.go` |

### `internal/api` (handlers for `api/openapi.yaml`; routing in generated `api.gen.go`)
| Name | Signature | Description | Defined in | Used by |
|---|---|---|---|---|
| `api.Server` | `struct{}` | Implements the generated `StrictServerInterface` | `backend/internal/api/server.go` | `backend/cmd/api/main.go` |
| `api.NewHandler` | `(s *Server) http.Handler` | Whole API through the generated router | `backend/internal/api/server.go` | `backend/cmd/api/main.go` |
| `Server.GetHealthz` | `(ctx, GetHealthzRequestObject) (GetHealthzResponseObject, error)` | `GET /healthz` liveness | `backend/internal/api/server.go` | generated router |

### Commands
| Name | Signature | Description | Defined in | Used by |
|---|---|---|---|---|
| `api.run` | `() error` | Wires config, logging and routes; serves until SIGINT/SIGTERM | `backend/cmd/api/main.go` | entrypoint |
| `worker.run` | `() error` | Loads config; blocks until a signal (jobs come in 2.6) | `backend/cmd/worker/main.go` | entrypoint |

## Runner (Go, `runner/`, Apache-2.0)
Generated API client and types: `runner/client/client.gen.go` (`make gen`).

| Name | Signature | Description | Defined in | Used by |
|---|---|---|---|---|
| `august.run` | `(args []string, stdout, stderr io.Writer) int` | Executes one CLI command (`version`, `help`) and returns the exit code | `runner/cmd/august/main.go` | entrypoint |

## Web (Next.js, `apps/web/`)
| Name | Signature | Description | Defined in | Used by |
|---|---|---|---|---|
| `site` | `{ name, description }` | Site name and description for metadata | `apps/web/src/content/marketing.ts` | `src/app/layout.tsx` |
| `hero` | `{ headline, subheadline, primaryCta, secondaryCta }` | Landing hero copy (from positioning) | `apps/web/src/content/marketing.ts` | `src/app/(marketing)/page.tsx` |
| `valueBlocks` | `readonly ValueBlock[]` | The four landing value blocks | `apps/web/src/content/marketing.ts` | `src/app/(marketing)/page.tsx` |
| `steps` | `readonly string[]` | "How it works" steps | `apps/web/src/content/marketing.ts` | `src/app/(marketing)/page.tsx` |
| `RootLayout` | `({ children }: LayoutProps<"/">) => JSX` | Root HTML layout, fonts, metadata | `apps/web/src/app/layout.tsx` | Next.js entrypoint |
| `LandingPage` | `() => JSX` | Placeholder landing page at `/` (full page in 5.1) | `apps/web/src/app/(marketing)/page.tsx` | Next.js route `/` |

Design tokens (status, severity, surface) live once in `apps/web/src/app/globals.css`.

## Agent (TS, `agent/`, Apache-2.0)
| Name | Signature | Description | Defined in | Used by |
|---|---|---|---|---|
| `LocatorKind` | `"role" \| "label" \| "testId" \| "text" \| "css"` | Locator kinds the agent records | `agent/src/locator/strategy.ts` | `pickBestLocator` |
| `LOCATOR_PREFERENCE` | `readonly LocatorKind[]` | Locator preference order, most stable first | `agent/src/locator/strategy.ts` | `rank` |
| `LocatorCandidate` | `interface { kind, value, name?, matchCount }` | One way to find an element, with its current match count | `agent/src/locator/strategy.ts` | `pickBestLocator` |
| `pickBestLocator` | `(candidates) => LocatorCandidate \| undefined` | Most stable candidate matching exactly one element, else undefined | `agent/src/locator/strategy.ts` | `agent/src/index.ts` (exported API), tests |
| `rank` | `(kind) => number` | Position in the preference order | `agent/src/locator/strategy.ts` | `pickBestLocator` |

## Shared TS config (`packages/eslint-config/`, root configs)
| Name | Signature | Description | Defined in | Used by |
|---|---|---|---|---|
| `base` | `(tsconfigRootDir: string) => Linter.Config[]` | Shared strict ESLint config (typescript-eslint strict + jsdoc) | `packages/eslint-config/index.mjs` | `apps/web/eslint.config.mjs`, `agent/eslint.config.mjs` |

| `Finding`, `RunStatus`, `FindingKind`, `Severity`, `Problem` | type aliases | Shared API types generated from OpenAPI | `packages/shared/src/index.ts` (from `src/api/schema.d.ts`) | web, agent (upcoming) |

Also shared: `tsconfig.base.json` (strict compiler options), `.prettierrc.json` (format), and the `catalog:` in `pnpm-workspace.yaml` (shared dependency versions).

## Tooling (bash)
| Script | Purpose |
|---|---|
| `scripts/commit.sh` | The only way to commit: one-line message (R6) |
| `scripts/setup.sh` | One-time setup: activates `.githooks` |
| `scripts/check-links.sh` | Fails on broken relative Markdown links |
| `scripts/checks/todo-format.sh` | Enforces the `TODO(owner, #issue): text` format (R5) |
| `.claude/hooks/*.sh` | Agent hooks: session notes, compaction notes, guards (R3, R4, R6) |
