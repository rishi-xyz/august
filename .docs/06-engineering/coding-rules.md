# Coding rules

> **TL;DR:**
> - Check the code index before writing a function.
> - Never repeat yourself.
> - Leave a note for every session and compaction.
> - Turn repeated errors into enforced rules.
> - Ship production-grade code: formatted, linted, typed, tested and documented.
>
> Rules R1–R5 come from the project owner. The defaults at the end were confirmed by the owner on 2026-12-12. All of it is mandatory.

## 0. How each rule is enforced
A rule that only lives in this file will eventually be broken, so every rule has an enforcement mechanism.

| Rule | Enforcement | Status |
|---|---|---|
| R1 Code index | `CLAUDE.md` instruction now. Later: generator script, pre-commit hook and CI check `make index-check` | instruction now; generator when code scaffolding starts |
| R2 DRY | Review; `jscpd` duplicate detection in CI; golangci `dupl` linter | at scaffolding |
| R3 Session and compaction notes | Hooks `.claude/hooks/session-start.sh`, `post-compact.sh`, `session-end.sh` | **live** |
| R4 Repeated error → rule | `.docs/errors/` process plus guard hook `.claude/hooks/guard.sh` + `guards.tsv` | **live** |
| R5 Production quality | Formatters, linters, type checks and tests in lefthook pre-commit and CI; merges blocked on failure | at scaffolding |

---

## R1. Code index: `.docs/code-index/index.md`
Every function, method and exported component is listed with:

| Field | Meaning |
|---|---|
| Name | `package.Func`, `Type.Method`, or `ComponentName` |
| Signature | parameters and return types |
| Description | one line: what it does (taken from its doc comment) |
| Defined in | `path/to/file.go:line` |
| Used by | the callers (`file:line`), or `entrypoint` / `exported API` / `test only` |

Rules:
- **Before** writing a function, search the index for one that does the same thing or something close. If one exists, reuse it or extend it.
- When you add, rename, change or delete a function, update the index **in the same commit**.
- When code scaffolding starts, `scripts/code-index/` generates the index from source: Go via `go/packages` + `go/types`, TypeScript via `ts-morph`. The description comes from the doc comment, so the comment is the single source of truth. Once the generator exists, hand edits to the index are forbidden, and CI regenerates the index and fails if anything differs.
- Split the index per area when it grows: `index.md` stays as the entry point and links to `backend.md`, `web.md` and `agent.md`.

## R2. DRY: do not repeat yourself in any form
- **Logic:** a second copy of an algorithm, validation, mapping or query means it must be extracted.
- **Types across languages:** API types are defined **once** in OpenAPI (`api/openapi.yaml`), then generated into Go (oapi-codegen) and TypeScript (openapi-typescript). Never hand-write a type in both languages.
- **Constants and config:** one definition each, e.g. `backend/internal/config` and `apps/web/src/config`. No magic numbers or strings repeated across files.
- **SQL:** queries live in `.sql` files compiled by `sqlc`. No duplicated inline SQL.
- **UI:** a repeated pattern becomes a component in `apps/web/src/components/`. Repeated Tailwind class groups become a component or a `cva` variant, not copy-paste.
- **Tests:** shared fixtures and builders go in `testutil/` (Go) and `test/fixtures/` (TS).
- **Docs:** link to the canonical doc instead of restating it.
- Shared code locations: `backend/internal/<domain>` for domain logic, `backend/pkg/` only for code that is truly reusable outside the project, and `packages/shared/` for TS shared between web and agent.

## R3. Session and compaction notes: `.docs/sessions/`
- **Every session** has `.docs/sessions/<YYYY-MM-DD>_<session-id-first-8>.md`, written from `TEMPLATE.md`. The SessionStart hook tells the agent the exact path.
  - Update it as decisions are made, not only at the end.
  - Content: goal, decisions with reasons, files changed, open questions, next steps.
- **Every compaction** is auto-saved by the PostCompact hook to `<date>_<id>_compaction-<n>.md`. Right after compaction the agent fills in its **Decisions** section.
- **At session end**, the SessionEnd hook writes a `status: stub` note if the agent wrote none. The next session is told to complete it.
- **At session start**, the SessionStart hook injects the learned rules, the two most recent notes and any unfinished stubs, so decisions carry over.
- A decision big enough to outlive the session (architecture, library choice) also gets an ADR in `.docs/06-engineering/decisions/`.

## R4. Errors become rules: `.docs/errors/`
1. **Log:** any error that took more than one attempt to fix goes in `errors.md`: ID, date, symptom, root cause, fix, occurrence count.
2. **Second occurrence** of the same root cause: increase the count and create a rule `LR-<nnn>` in `learned-rules.md` (rule, why, enforcement).
3. **Enforce it**, choosing the strongest option that works:
   1. a lint rule (golangci-lint config, or ESLint `no-restricted-syntax` / custom rule)
   2. a CI or script check in `scripts/checks/`
   3. an agent-time guard: a line in `.claude/hooks/guards.tsv`, which `guard.sh` uses to block matching Bash commands or file writes before they run
   4. text in `learned-rules.md` only, when none of the above can express it
4. The rule records its enforcement mechanism. Learned rules are injected into every session.

## R5. Production-level quality
**Go**
- `gofumpt` + `goimports` formatting.
- `golangci-lint` with zero warnings. Linters: govet, staticcheck, errcheck, revive (`exported` doc comments required), gosec, gocritic, errorlint, bodyclose, contextcheck, dupl, cyclop, misspell, unparam.
- `go test -race ./...`.

**TypeScript**
- `tsc --noEmit` with `strict`, `noUncheckedIndexedAccess`, `exactOptionalPropertyTypes`.
- ESLint flat config with `typescript-eslint` `strictTypeChecked`, `eslint-plugin-jsdoc` (require docs on exports), `jsx-a11y`.
- Prettier with `prettier-plugin-tailwindcss`.
- No `any`. Use `unknown` plus `zod` at every boundary: API responses, env, config, and LLM output.

**Code marking**
- Every exported symbol has a doc comment saying *what* it does and *why* it exists.
- `TODO(owner, #issue): text` and `FIXME(owner, #issue): text`. A bare TODO fails lint.
- `// SECURITY:` marks code that handles secrets, auth, sandbox isolation or untrusted input. These sections always get extra review.
- No commented-out code, no dead code, no `console.log` or `fmt.Println` debugging left behind.

**Gates**
- lefthook pre-commit runs format, lint, type check and the code-index check.
- CI on every PR runs all of that plus tests, `jscpd`, `govulncheck`, `osv-scanner` and `gitleaks`.
- Nothing merges unless every gate is green.

---

## Defaults (confirmed 2026-12-12)
- **Errors (Go):** wrap with context, `fmt.Errorf("doing x: %w", err)`. Never ignore an error. Never use `panic` outside `main`/init. Errors are values. Domain errors are sentinel types in their package.
- **Errors (TS):** typed results at boundaries. Never swallow an error in `catch`. User-facing errors are mapped in one place.
- **Logging:** structured logs only (`log/slog` JSON in Go, `pino` in Node). Never log secrets, tokens or customer code. Every request and run carries a `run_id` / `trace_id` via OpenTelemetry.
- **Context:** every Go function that does I/O takes `ctx context.Context` first and respects cancellation and timeouts.
- **Size:** functions around 50 lines or fewer, files around 400 lines or fewer. Beyond that, split. Cyclomatic complexity of 15 or less (enforced by `cyclop`).
- **Naming:** Go follows Effective Go. TS uses `camelCase` for functions, `PascalCase` for components and types, `kebab-case` file names. Names say intent; no abbreviations beyond common ones (`ctx`, `id`, `url`).
- **Global state:** none. Dependencies are passed explicitly (constructor injection). Interfaces are defined where they're consumed.
- **Next.js:** Server Components by default; `"use client"` only when needed. Data fetching goes through one typed API client generated from OpenAPI. No business logic inside components.
- **Testing:** unit tests for every domain function; integration tests for DB, queue and sandbox with testcontainers; Playwright E2E for the dashboard's critical flows. Coverage target ≥ 80 % on `internal/` domain packages. Tests are table-driven in Go.
- **Git:**
  - Branches named `feat/…`, `fix/…`, `chore/…`, `docs/…`.
  - Conventional Commits, enforced by commitlint.
  - Small PRs, ideally under 400 changed lines.
  - Squash merge.
  - No direct pushes to `main`.
- **Security:**
  - Secrets come only from the environment or a secrets manager; `.env*` files are gitignored.
  - All input from outside (webhooks, API, LLM output, customer repo files) is validated.
  - GitHub webhook signatures are verified.
  - Least-privilege tokens.
- **AI safety:** model output never reaches an execution path outside the sandbox. Suggested fixes are rendered as text or PR suggestion blocks only. Prompts are versioned in files, and every LLM call has a token budget and is logged with its cost.
- **Dependencies:** add a dependency only with a reason recorded in the PR. Pin versions. Renovate handles updates.
