# Build checklist

> The master task list for the whole product.
> - Work top to bottom.
> - After **every task**, commit with `scripts/commit.sh "<one line>"` (rule R6), then tick the box in the same commit.
> - A phase is done when all its boxes are ticked and its exit check passes.
> - Statuses: `[ ]` to do · `[x]` done · `[~]` in progress · `[-]` dropped (say why).

## Phase 0: Foundation (docs, rules, tooling)
- [x] 0.1 Product idea and decisions recorded (vision, session note)
- [x] 0.2 Market and competitor research (`01-research/`)
- [x] 0.3 Owner rules R1–R5 plus confirmed defaults; agent hooks (session, compaction, guard)
- [x] 0.4 Git repo, `.gitignore`, commit tooling (`scripts/commit.sh`, `.githooks/commit-msg`, guard R6)
- [x] 0.5 Restructure `.docs/` into clear folders: rules, research, decisions, agent memory
- [x] 0.6 ADRs for decisions already made: Go, TS agent, open-core licence, Postgres queue, commit policy
- [x] 0.7 Product docs: MVP PRD, user flows, roadmap (`02-product/`)
- [x] 0.8 Architecture docs: system overview, control plane, sandbox, AI test agent, test phases, data model, API, GitHub integration, `august.yml` spec (`03-architecture/`)
- [x] 0.9 Security threat model (`05-security/`)
- [x] 0.10 Frontend docs: landing page, auth/RBAC, dashboard page specs (`04-frontend/`)
- [x] 0.11 Ops docs: local dev, deployment (AWS or GCP, pending credits), observability (`07-ops/`)

**Exit check:** every planned doc exists and the owner has reviewed the architecture. Passed 2026-12-13 (ADR-0004/0005 accepted).

## Phase 1: Repo scaffold and quality gates
- [x] 1.1 Monorepo layout (`apps/web`, `backend`, `agent`, `action`, `packages/shared`, `api`, `deploy`) + root `Makefile`
- [x] 1.2 Go module skeleton (`cmd/api`, `cmd/worker`, `cmd/cli`), `gofumpt`, `golangci-lint` config
- [x] 1.3 Next.js app (TS strict, Tailwind, ESLint strictTypeChecked, Prettier)
- [x] 1.4 Test agent package (TS + Playwright) skeleton
- [x] 1.5 OpenAPI spec + codegen to Go (oapi-codegen) and TS (openapi-typescript)
- [x] 1.6 `.githooks/pre-commit` runs `make check test` (lefthook dropped: our own hooks are simpler and keep `commit-msg`)
- [x] 1.7 Code-index generator (Go `go/packages`, TS compiler API) + `make index-check`
- [x] 1.8 CI workflow: lint, typecheck, tests, jscpd, gitleaks, govulncheck, osv-scanner, actionlint (SHA-pinned actions)
- [x] 1.9 Local `docker-compose`: Postgres, SeaweedFS (local S3), Mailpit

**Exit check:** `make check` passes on a clean clone, and CI is green. `make check` passes; CI green waits on a GitHub remote (owner deferred it, 2026-12-13).

## Phase 2: Backend core (MVP)
- [x] 2.1 Config, structured logging, OpenTelemetry, health endpoints
- [x] 2.2 DB schema + migrations + sqlc (orgs, users, memberships/roles, repos, runs, flows, steps, findings, artifacts)
- [x] 2.3 Auth: GitHub OAuth + email magic link, sessions
- [x] 2.4 RBAC: Owner / Admin / Member / Viewer, enforced in middleware
- [x] 2.5 GitHub App: install flow, webhook signature verification, push/PR events
- [x] 2.6 Runs API + River job queue + orchestrator state machine (also: enqueue runs from webhooks, cancel a PR's older runs, repo sync as a job)
- [x] 2.7 Artifact storage (S3; SeaweedFS locally) with signed URLs
- [x] 2.8 GitHub Check Runs + PR summary comment (also: re-run from GitHub's "Re-run" buttons)
- [x] 2.9 Auth hardening: per-IP rate limits on `/v1/auth/*` (client IP from a trusted proxy), send sign-in email from a River job, periodic cleanup of expired sessions, login tokens and old webhook deliveries, periodic `github.sync` reconcile of every installation
- [x] 2.10 Invites API: create (emailed link, role ≤ inviter's), list, revoke, accept on sign-in; `invites` table
- [x] 2.11 Retention: a daily job prunes runs and artifacts by plan (Free 7 days, Team 90) and deletes their objects; drops uploads never completed after a day

## Phase 3: Sandbox and runner
- [x] 3.1 Sandbox provider interface
- [x] 3.2 Docker provider (gVisor-hardened), default-deny egress, resource limits, TTL
- [x] 3.3 Repo boot: clone at SHA, stack auto-detect, compose support, DB + seed + test users (devcontainer moved to 3.8)
- [x] 3.4 `august.yml` parser + validation + "blocker" reporting when the app won't boot
- [x] 3.5 Third-party stubs: Mailpit, mock OAuth IdP, Stripe test mode, egress allowlist
- [x] 3.6 Runner protocol: per-run tokens (scoped to one run, TTL), config / events / artifacts (+ complete) / results endpoints, `Idempotency-Key`
- [x] 3.7 JSON Schema for `august.yml` generated from `runner/config`, published for editor validation
- [x] 3.8 Read `devcontainer.json` in detection: `forwardPorts` and the databases in its compose file fill gaps. Its image, Dockerfile and `postCreateCommand` are deliberately not used (an editing environment, not how to start the app; see sandbox.md)

## Phase 4: AI test agent
- [x] 4.1 LLM gateway (provider-agnostic, Claude default), token budgets, cost logging
- [x] 4.2 App exploration → flow graph
- [x] 4.3 Flow execution with Playwright: screenshots, video, trace, console/network capture
- [x] 4.4 Cached deterministic replay + self-healing
- [x] 4.5 Impact mode: diff → affected flows
- [x] 4.6 Existing test runner (JUnit/TAP parsing)
- [x] 4.7 Baseline security: Semgrep, osv-scanner, gitleaks, ZAP baseline against the sandbox only
- [x] 4.8 Triage: dedupe, severity, reproduce-before-report, suggested fix (text only)
- [x] 4.9 Run pipeline: `august run` drives one run end to end (config → clone → boot → tests → flows: explore/replay/heal → security → events, artifacts, results), and the cloud `Launcher` starts it in the run's sandbox in place of `NoSandbox`
- [x] 4.10 Selectable model providers (free, cheap, local; [ADR-0012](decisions/0012-model-providers.md)): (a) control plane, CLI and Action ✓ · (b) per-org settings API ✓ · (c) settings page ✓
- [x] 4.11 See a first run: exploring is captured like a replay (screenshots, video, trace, logs) and attached to its draft; `make dev` starts everything locally ✓
- [x] 4.12 First run on a real app: builds that install packages work (E-028), and exploring that runs out of time keeps its work and says so (E-029) ✓
- [x] 4.13 Crawl: every button, link and field is tried without a model; what broke becomes findings, and the run page lists what was and was not tried ([test-agent](03-architecture/test-agent.md#crawl)) ✓
- [x] 4.14 Backend checks: what the pages ask of the backend is sent again with bad input, signed out and as another user, Socket.IO messages included ([test-agent](03-architecture/test-agent.md#backend-checks)) ✓
- [x] 4.15 Faster, more honest exploring: several steps per reply, no thinking on local models, a flow needs an assertion and is replayed before it is proposed ✓
- [x] 4.16 First run on a normal web app (sign-in, database, API routes): the crawl waits for slow answers and leaves closed drawers alone, no false alarms about sign-in routes or preloaded pages, builds follow `.dockerignore` ✓

## Phase 5: Dashboard and landing page
- [x] 5.1 Landing page (copy from `01-research/strategy/positioning.md`)
- [x] 5.2 Auth pages, org creation, invites, roles
- [x] 5.3 GitHub connect + repo setup wizard (AI-proposed `august.yml`, human approves): (a) connect GitHub, repos list, onboarding ✓ · (b) detect + propose API ✓ · (c) wizard page ✓
- [x] 5.4 Runs list + run detail waterfall (and `GET …/runs/{run}/events` SSE): (a) run detail, findings and events API ✓ · (b) pages ✓
- [x] 5.5 Flow viewer: step screenshots, video, Playwright trace, logs: (a) recordings linked to their flow run, API ✓ · (b) viewer page ✓ (the trace is a download; embedding its viewer needs its own origin)
- [x] 5.6 Findings inbox + trends (pass rate, flakiness): (a) inbox and triage API ✓ · (b) inbox pages ✓ · (c) trends ✓
- [x] 5.7 Settings: secrets, members, billing placeholder: (a) the runner removes secrets from its results ✓ · (b) secrets store, API and delivery to runs ✓ · (c) pages: secrets, runner tokens, billing placeholder ✓ (general and members landed in 5.2)
- [x] 5.8 Setup wizard dry run: boot the proposed `august.yml` before it is in the repository, with live progress (split from 5.3; needs the live run view from 5.4). (a) the runner reports each phase as it starts and ends ✓ · (b) dry runs in the API and runner ✓ · (c) the wizard step ✓
- [x] 5.9 Flow library page (`/[org]/flows`): flows per repository, versions, approve a draft or healed version, export (US-18; the API is there since 4.4)
- [x] 5.10 Dashboard UI/UX pass: a run opens with its verdict and the screenshots behind it, steps and errors in plain words, one box per section, filters that apply at once, every page usable at 375 px ✓

## Phase 6: Self-hosted runner (open source)
- [x] 6.1 Runner CLI packaged (Apache-2.0): `august run`/`validate` surface and exit codes, reproducible static binaries + checksums, runner and agent images, release workflow (`runner/README.md`)
- [x] 6.2 GitHub Action wrapper (`action/`): composite, checksum-pinned CLI release, exit codes as output (`action/README.md`)
- [x] 6.3 Results upload with an org API token, or local HTML report only: `runner/upload`, `runner/htmlreport`, `POST /v1/runner/runs`, token API (dashboard page in 5.7)

## Phase 7: Beta
- [ ] 7.1 5 design partners onboarded; measure boot rate, false-positive rate, cost per run
- [ ] 7.2 Billing (Stripe): Free (10 cloud runs) / Team $299 / Enterprise
- [ ] 7.3 Launch: open-source repo, Hacker News, GitHub Marketplace

## Later
- API/contract testing · Android emulator · Electron/desktop · GitLab/Bitbucket · SSO/SCIM/audit log · Firecracker microVMs · BYO cloud
