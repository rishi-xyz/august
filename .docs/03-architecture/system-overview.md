# System overview

> **TL;DR:** three trust zones: the **control plane** (ours), the **runner + agent** (ours, open source), and the **app under test** (the customer's untrusted code). The app under test never sees our credentials, and the agent reaches it only over a private sandbox network.

## Components
```mermaid
flowchart TB
  subgraph GitHub
    GHA[GitHub App webhooks]
    CHK[Checks + PR comments]
    ACT[Customer Actions runner]
  end
  subgraph ControlPlane[Control plane: closed source]
    WEB[Next.js dashboard + landing]
    API[Go API: REST, webhooks, auth/RBAC]
    WRK[Go worker: River jobs, orchestrator]
    LLMP[LLM proxy: budgets + cost log]
    PG[(Postgres: state + River queue)]
    S3[(S3 / GCS; SeaweedFS locally: artifacts)]
  end
  subgraph Sandbox[Sandbox, one per run: our cloud OR customer runner]
    RUN[Runner: Go, OSS]
    AG[Agent container: TS + Playwright, OSS]
    APP[App under test: customer code + DB + stubs]
  end
  GHA --> API
  WEB --> API
  API --> PG
  WRK --> PG
  WRK -->|create / destroy| RUN
  RUN --> APP
  RUN --> AG
  AG -->|private network only| APP
  AG -->|scoped run token| LLMP
  RUN -->|results + presigned uploads| API
  RUN --> S3
  API --> CHK
  ACT -.self-hosted mode.-> RUN
```

| Component | Language | Licence | Responsibility |
|---|---|---|---|
| Dashboard + landing (`apps/web`) | Next.js, TS, Tailwind | closed | Marketing site, auth UI, org/repo setup, runs, flow viewer, findings, trends |
| API (`backend/cmd/api`) | Go | closed | REST `/v1`, GitHub webhooks, auth + RBAC, presigned artifact URLs, runner protocol |
| Worker (`backend/cmd/worker`) | Go | closed | River jobs: run orchestration, sandbox lifecycle (cloud mode), triage, GitHub reporting |
| LLM proxy (`backend/internal/llm`) | Go | closed | Holds provider keys; enforces per-run token budgets; logs cost. Cloud mode only. |
| Runner (`runner/`, CLI `august`) | Go | **Apache-2.0** | Reads `august.yml`, creates sandbox containers, boots the app, runs tests and scanners, drives the agent, assembles results |
| Agent (`agent/`) | TS + Playwright | **Apache-2.0** | Explores, replays and heals flows in a headless browser; captures screenshots, video, trace, console and network |
| Action (`action/`) | YAML + bash (composite) | **Apache-2.0** | Runs the runner inside a customer's GitHub Actions job |

## Trust boundaries
| Boundary | Rule |
|---|---|
| Control plane ↔ sandbox | The runner authenticates with a **per-run token** (scoped to one run, short TTL). Artifacts upload through **presigned URLs**; the runner never gets bucket credentials. |
| Agent ↔ app under test | Separate containers. They share only the internal sandbox network. The agent's LLM token is **never** in the app's environment. |
| App under test ↔ internet | **Default-deny egress.** Allowlist from `august.yml`; third parties are stubbed ([sandbox](sandbox.md#networking)). |
| Model output ↔ anything | Treated as untrusted input; validated; can only drive the browser inside the sandbox ([ADR-0007](../decisions/0007-ai-suggests-never-commits.md)). |

## Life of a run (cloud mode)
1. A GitHub webhook arrives; the API verifies the signature and dedupes by delivery ID.
2. In one transaction, the API inserts a `run` (status `queued`) and enqueues a `run.orchestrate` job ([ADR-0004](../decisions/0004-postgres-river-queue.md)).
3. The API creates a Check Run ("in progress") with a dashboard link.
4. The worker picks up the job, mints a run token, and starts a sandbox through the provider ([sandbox](sandbox.md)).
5. The runner, inside the sandbox host, clones the repo at the SHA (with a short-lived installation token, read-only), resolves `august.yml`, and boots the app.
6. The runner executes phases: existing tests → flows (agent) → security. See [test phases](test-phases.md). It streams phase events to the API and uploads artifacts.
7. The worker triages: dedupe, reproduce-before-report, severity, text-only fix suggestions.
8. The worker updates the Check conclusion and upserts the single PR comment.
9. The sandbox is destroyed (TTL is a backstop).

**Self-hosted mode** differs only in steps 4–5. The customer's Actions job runs `august` directly; the LLM key comes from the customer's secrets. With an org token, results go to the API; without one, an HTML report is written.
