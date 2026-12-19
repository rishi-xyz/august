---
session: api-tokens-upload (parallel agent, worktree agent-a6d272d5547df5b5e; taken over 2026-12-19 after the first agent was cut off)
date: 2026-12-17
status: done
---

# 2026-12-17 — Checklist 6.3: results upload with an org API token, or a local HTML report

## Summary
Self-hosted runs can now report to the dashboard. Admins create, list and revoke org API tokens (`aug_…`). A runner with a token registers a run (`POST /v1/runner/runs`) and gets an ordinary run token, so the rest of the runner protocol is the cloud runner's, unchanged. The open-source client `runner/upload` registers and sends a `result.Run` (artifacts, phases, findings), with retries. `runner/htmlreport` writes the local, self-contained HTML report. `august run` reads and checks `AUGUST_TOKEN` and `AUGUST_API_URL` and passes them to the pipeline (4.9 calls the client and the report). The run pipeline itself is 4.9's work and is not built here.

## Decisions
- **A token only registers runs; the run token does the rest.** One scope (`runner`) and one new endpoint. The runner protocol, its idempotency and its checks stay the same for cloud and self-hosted runs.
- **The token is `aug_` + 43 base64url characters (256 bits), stored as SHA-256 plus a 12-character prefix, and returned once with `no-store`.** Same scheme as the session and run tokens (`internal/token`). The prefix lets people tell tokens apart and lets secret scanners match them. `upload.TokenPrefix` is the one home for the prefix; the backend imports it (R2).
- **A registered run goes straight to booting, with no orchestrate job.** The customer's runner is already running. `orchestrator.RegisterSelfHosted` shares `insertRun` (PR supersede) with `CreateRun`. `orchestrator.MintToken` is shared with the orchestrate worker.
- **A self-hosted run gets no clone token, no secrets and no LLM gateway.** It has the checkout, the secrets are the customer's, and it brings its own model key. The gateway answers 403 (`gateway.ErrSelfHosted`). Triage already skips the model for these runs.
- **Rate limits are 300 requests per IP and 60 registrations per token, each per 10 minutes.** The IP limit runs before any database lookup of the token. It is generous because GitHub-hosted runners share addresses. **At most 50 unrevoked tokens per org**, counted under a lock on the org row.
- **`AUGUST_API_URL` has no default.** The product's domain isn't chosen yet. A default pointing at a domain we may not own could send customers' tokens to a stranger. The URL must be `https://`, or `http://` to loopback, and be a bare origin.
- **Malformed token or URL → exit 2 before anything is sent.** No error message repeats the token.
- **The local HTML report is written with or without a token.** It's a file on the customer's own machine and is useful as a CI artifact, especially when an upload fails. US-20 says "uploads results only", but writing a local file leaks nothing.
- **The HTML report moved to `runner/htmlreport`.** `runner/report` was taken by 4.6's JUnit/TAP parser, which landed meanwhile.
- **Registration is not retried after a 500 or a lost connection, only on 429/502/503/504.** It has no Idempotency-Key, so a retry could create a second run. A 504 retry can still do that; the reaper or PR supersede cleans it up (documented in api.md).
- **The severity order and the default `fail_on` live in `runner/result`, both tested against the OpenAPI enum.** The backend's `results.DefaultFailOn` derives from `result.DefaultFailOn`. 4.8 had meanwhile moved the backend's comparison to `store.Severity.AtLeast`, so that one stays.
- **Tokens belong to the org, not their creator.** `created_by` is `SET NULL` when that user is deleted, and the token keeps working until revoked.

## Files changed
- Backend: `store/migrations/00014_api_tokens.sql`, `store/queries/api_tokens.sql` (+ gen), `queries/repos.sql` (`GetRepoByName`), `internal/selfhosted/`, `api/selfhosted.go` + test, `api/guard.go` (orgToken scheme, per-IP limit), `api/server.go`, `api/auth.go` (`noStoreHeader`), `api/runner_ops.go`, `api/llm.go`, `gateway/gateway.go`, `githubapp/clone.go`, `orchestrator/{orchestrator,workers}.go` + test, `results/results.go`, `store/enums_test.go`, `cmd/api/main.go`
- Contract: `api/openapi.yaml` (tokens, `registerRunnerRun`, `orgToken` scheme) + generated Go/TS
- Runner: `runner/upload/` (client, retries, `check.go`), `runner/htmlreport/`, `runner/result/{run,image}.go`, `runner/cmd/august/run.go` + `run_test.go`, `runner/pipeline/pipeline.go` (Options.APIURL), `runner/README.md`
- Docs: `03-architecture/api.md`, `03-architecture/data-model.md`, `05-security/threat-model.md` (T21), checklist

## Errors hit
- The first agent was cut off with all work uncommitted. The takeover stashed it, rebased three times (4.6/4.7/4.8, then 6.1, then 4.4 flows) and re-applied it; the last brought conflicts in `server.go`, `enums_test.go` and `data-model.md`, merged by keeping both sides.
- Conflicts: `runner/report` already existed (renamed to `htmlreport`). `results.go` conflicted because triage now concludes runs (took main's version). The self-hosted tests expected `failed` where results now leave the run `triaging`.
- `guard.go` had a leftover `_ = err` on the org-token path, which ignored authentication failures. Fixed before any commit.

- `make test` once failed in `runner/boot` and `runner/sandbox/docker`: Docker Hub answered 502 Bad Gateway, and a container removal raced another agent's. Both passed on rerun; not this change.

## Open questions
- The API's public URL, to give `AUGUST_API_URL` a default once the product is named and the domain is owned (owner).
- The CLI's exit code with a token: the dashboard's verdict comes from triage after `results`, but the run token stops working once the run ends. 4.9/6.2 must choose between the local verdict (stricter: it counts findings the repository already had) and a new endpoint to wait for the conclusion.
- Should removing a member revoke the tokens they created? Currently no; tokens belong to the org (owner).

## Next steps
- 4.9: call `upload.Register` before booting and `Session.Send` at the end when `Options.Token` is set. Always call `htmlreport.WriteFile(filepath.Join(OutDir, htmlreport.FileName), …)`.
- 6.2: the Action passes `token` → `AUGUST_TOKEN` and a URL input → `AUGUST_API_URL`.
- 5.7: Settings → Runners page (list, create with copy-once, revoke) on these endpoints.
