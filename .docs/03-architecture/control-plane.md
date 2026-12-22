# Control plane (Go API + worker)

> **TL;DR:** two binaries from one module. The **API** is stateless HTTP. The **worker** runs River jobs. All state is in Postgres. A run is a state machine advanced only by jobs, never by request handlers.

## API (`backend/cmd/api`)
- Router: the standard library `net/http` mux (Go 1.22+ patterns), generated from OpenAPI by `oapi-codegen` (`std-http-server` + `strict-server`). Errors use `application/problem+json`.
- Middleware order: request ID → OTel trace → access log → recover → auth (session cookie or bearer) → RBAC → handler. The access log sits outside recover so a request that panics is still logged with its 500 (`backend/internal/httpx.Wrap`).
- Endpoints: [api.md](api.md). Webhooks: [github-integration.md](github-integration.md).

## Worker (`backend/cmd/worker`)
River workers, one per job kind (`backend/internal/jobs` defines the kinds and the client). Each job is **idempotent**: re-running it after a crash must be safe. Arguments carry IDs only. Jobs are inserted in the same transaction as the rows they act on (`store.Tx`, ADR-0004).

Built in 2.6:
- **`run.orchestrate`:** unique per run, 5 attempts. It moves the run queued → booting, mints the run token (replacing any earlier one) and calls a `Launcher` with it.
  - With `AUGUST_LAUNCHER=docker` the launcher is `launch.Docker` (built in 4.9). It starts the run's job container, `august job`, which does the rest ([sandbox](sandbox.md#cloud-runs), [ADR-0011](../decisions/0011-cloud-job-containers.md)). Launching again removes the run's earlier job first, since its token was replaced.
  - Without a launcher (`AUGUST_LAUNCHER` unset or `none`) it is `NoSandbox`. The job is cancelled, not retried, and the reaper later times the run out.
  - A retry finding the run already booting launches again, so `Launch` must be idempotent.
- **`run.reap`:** runs every minute and on start. It times out runs booting or testing longer than `AUGUST_RUN_TIMEOUT` (default 30m, the sandbox TTL).
- **`github.sync`:** re-lists an installation's repositories, from the `installation_repositories` webhook.
- **`github.report`** (built in 2.8): makes GitHub show a run's current state (Check Run; for a finished PR run, the summary comment). `orchestrator.Transition` and `CreateRun` enqueue it in the same transaction as every state change, so no change can skip reporting. Not unique; reports of one run are serialized by an advisory lock and each sends the whole current state, so retries and reordered jobs converge. Details: [github-integration](github-integration.md#reporting).

Built in 2.9:
- **`auth.magic_link`:** creates a sign-in token and emails the link (5 attempts). The worker owns the mailer; the API only enqueues.
- **`github.sync_all`** (every 6 hours): enqueues `github.sync` for every active installation, catching webhooks GitHub never delivered. A sync that finds the installation gone from GitHub (404) marks it deleted with its repos.
- **`maintenance.cleanup`** (hourly, and on start): deletes expired sessions and sign-in tokens, webhook delivery IDs older than 7 days, and rate-limit windows older than a day.
- **`maintenance.retention`** (daily): prunes runs by plan and abandoned uploads, deleting their S3 objects ([retention](data-model.md)).

Built in 4.8:
- **`run.triage`:** unique per run, 10 attempts, 30-minute timeout. `orchestrator.Transition` enqueues it in the same transaction that moves a run to triaging, which the runner's results do. In one transaction it stores each finding's verdict: new vs baseline, reproduce-before-report, suppressions and severity. Outside any transaction it asks the gateway for text-only fixes. In a last transaction it concludes the run by its `fail_on` (`runs.fail_on`, kept with the results), triaging → reporting → passed / failed. Only database errors fail the job; a model call that fails or is over budget just leaves no suggestion. Rules: [test-phases](test-phases.md#triage-rules).
  - A run whose triage job is discarded after its attempts stays triaging. The reaper does not time triaging runs out yet; see the open question in the 4.8 session note.

The other jobs arrive with their phases: `run.phase_event` (3.x). The sandbox-destroying half of `run.reap` arrives in 3.2.

| Job | Does | Next |
|---|---|---|
| `run.orchestrate` | Mint run token, create sandbox (cloud mode), start the runner | waits for runner events |
| `github.report` | Sync the Check Run and, once a PR run finishes, the PR comment | — (reports every state) |
| `run.phase_event` | Record phase start/finish, artifacts, partial results | advances state |
| `run.triage` | Dedupe vs the baseline, reproduce check, suppressions, severity, text-only fix suggestions | moves the run to reporting, then passed / failed |
| `run.reap` (periodic) | Destroy sandboxes past TTL; time out stuck runs | — |
| `github.sync` (+ periodic `github.sync_all`) | Reconcile installations and repos | — |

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
- Transitions live in **one** function (`orchestrator.Transition`), which checks that each move is legal, inside a transaction. The database update is a compare-and-set, so a stale copy of a run cannot move it (`ErrStale`). A test mirrors this diagram edge by edge.
- A newer push to the same PR **cancels** the older in-flight run: `orchestrator.CreateRun` does it in the same transaction as the new run. Making it configurable comes with `august.yml` (3.4).
- `POST …/runs/{run}/cancel` works while queued, booting or testing; after that the run is past cancelling (409). Stopping the sandbox of a canceled run arrives with sandboxes (3.2).
- `passed` / `failed` / `blocked` map to Check conclusions `success` / `failure` / `action_required`.

## Cross-cutting
| Concern | Approach |
|---|---|
| Config | `internal/config`: env vars parsed once at start into a typed struct; validation fails fast |
| Logging / tracing | `slog` JSON + OpenTelemetry. `run_id`, `org_id` and `trace_id` on every line. See [observability](../07-ops/observability.md) |
| DB access | `sqlc`-generated queries; `store.WithTx(ctx, fn)` is the only way to run a transaction |
| Secrets at rest | Envelope encryption ([below](#secrets-at-rest)) |
| Multi-tenancy | Every table has `org_id`; every query filters by it. RBAC middleware puts the caller's org in `ctx` |

## Secrets at rest
Built in 5.7 (`internal/secrets`). It holds the values `august.yml` names (`app.secrets`, test users' passwords).
- **Two layers of AES-256-GCM.** Each org has a random data key that encrypts its secrets. `org_keys` stores that key wrapped by `AUGUST_SECRETS_KEY`, which is only in the API's environment, so a copy of the database alone reveals nothing (T13).
- **Bound to their place.** Each ciphertext is tied to its org, repository and name; one copied to another row does not open.
- **Write-only.** The dashboard API lists names and dates. Only `ForRun` decrypts, for the runner's `config` call, and never for a run from a fork (T5) or a self-hosted run (T21).
- **Losing the key loses the secrets.** `org_keys.key_id` names the wrapping key, so a wrong one is reported as such.
- **Not built:** a KMS doing the wrapping (waits for the cloud choice) and rotating the wrapping key (rewrap `org_keys`; the secrets stay as they are).
