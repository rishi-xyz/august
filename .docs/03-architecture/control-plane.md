# Control plane (Go API + worker)

> **TL;DR:** two binaries from one module. The **API** is stateless HTTP. The **worker** runs River jobs. All state is in Postgres. A run is a state machine advanced only by jobs, never by request handlers.

## API (`backend/cmd/api`)
- Router: the standard library `net/http` mux (Go 1.22+ patterns), generated from OpenAPI by `oapi-codegen` (`std-http-server` + `strict-server`). Errors use `application/problem+json`.
- Middleware order: request ID → OTel trace → access log → recover → auth (session cookie or bearer) → RBAC → handler. The access log sits outside recover so a request that panics is still logged with its 500 (`backend/internal/httpx.Wrap`).
- Endpoints: [api.md](api.md). Webhooks: [github-integration.md](github-integration.md).

## Worker (`backend/cmd/worker`)
River workers, one per job kind. Each job is **idempotent**: re-running it after a crash must be safe.

| Job | Does | Next |
|---|---|---|
| `run.orchestrate` | Mint run token, create sandbox (cloud mode), start the runner | waits for runner events |
| `run.phase_event` | Record phase start/finish, artifacts, partial results | advances state |
| `run.triage` | Dedupe vs history, reproduce check, severity, LLM summary and fix suggestions | `run.report` |
| `run.report` | Update Check conclusion, upsert PR comment | terminal state |
| `run.reap` (periodic) | Destroy sandboxes past TTL; time out stuck runs | — |
| `github.sync` (periodic) | Reconcile installations and repos | — |

## Run state machine
```mermaid
stateDiagram-v2
  [*] --> queued
  queued --> booting: orchestrate
  booting --> blocked: boot failed (Blocker finding)
  booting --> testing: health check ok
  testing --> triaging: all phases done
  triaging --> reporting
  reporting --> passed
  reporting --> failed
  queued --> canceled
  booting --> canceled
  testing --> canceled
  booting --> timed_out
  testing --> timed_out
  blocked --> [*]
  passed --> [*]
  failed --> [*]
  canceled --> [*]
  timed_out --> [*]
```
- Transitions live in **one** function (`orchestrator.Transition`), which checks that each move is legal, inside a transaction.
- A newer push to the same PR **cancels** the older in-flight run (configurable).
- `passed` / `failed` / `blocked` map to Check conclusions `success` / `failure` / `action_required`.

## Cross-cutting
| Concern | Approach |
|---|---|
| Config | `internal/config`: env vars parsed once at start into a typed struct; validation fails fast |
| Logging / tracing | `slog` JSON + OpenTelemetry. `run_id`, `org_id` and `trace_id` on every line. See [observability](../07-ops/observability.md) |
| DB access | `sqlc`-generated queries; `store.WithTx(ctx, fn)` is the only way to run a transaction |
| Secrets at rest | Envelope encryption: a per-org data key, wrapped by a KMS key (local: a key from env) |
| Multi-tenancy | Every table has `org_id`; every query filters by it. RBAC middleware puts the caller's org in `ctx` |
