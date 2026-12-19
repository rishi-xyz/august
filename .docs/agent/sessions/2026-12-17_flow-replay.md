---
session: flow-replay (parallel agent, worktree agent-ae824e024c62d3903)
date: 2026-12-17
status: done
---

# 2026-12-17 — Checklist 4.4: cached deterministic replay + self-healing

## Summary
Finished 4.4. The agent side (replay = `runFlow` over structured steps, healing in `agent/src/run/heal.ts`) landed earlier in 5bd51c5. This session took over a stopped agent's uncommitted flow storage and completed it: migration `00013_flows.sql`, `internal/flow`, the runner endpoints (approved flows to replay, drafts, healed versions, flow runs) and the dashboard endpoints (list flows, list versions, approve, export), all checked against the contract. Added `agent/src/run/report.ts`, which turns a replay result into the contract's flow-run and healed-version bodies. `make check test` passes.

## Decisions
- **Structured steps are the stored replay source** (`flow_versions.steps` jsonb); the Playwright script is kept for review and export only. Reason: replay never evaluates model-written code (ADR-0007).
- **Every flow body is checked against the embedded OpenAPI schema** (`conform` in `api/flows.go`, kin-openapi): the generated server skips lengths, enums and `oneOf`. Reason: stored steps run in later runs, so only the closed `Step` set may get in.
- **Versions are immutable and one per flow is approved**, enforced in the database (trigger + partial unique index), approval in one transaction with the flow locked. Reason: an approved version must be exactly what a person reviewed.
- **Nothing replays until a person approves it**; healed versions wait for review like drafts (approval needs the `triage` capability). Reason: the AI only suggests (safety principle).
- **Uploads are idempotent by content** (steps equal to a live version return it); flow runs use `Idempotency-Key`. Reason: safe runner retries without duplicate versions.
- **Run isolation**: a runner sees and heals only its own repository's flows; step screenshots must be its own run's artifacts (DB key + `artifact.CheckOwned`). `CheckOwned` replaced the per-ID `GetArtifactRun` checks in `runner_ops.go` and `results.go` (one home, R2).
- **A healed version is proposed only when the healed flow then passed end to end** (`healedVersion`). Reason: every proposed step is then verified; a heal followed by a failure is still reported in the flow run (mode `heal`, `healed_from` per step) for people to see.
- **A screenshot that was not uploaded is left out of the report**, and step errors are capped at the contract's 5000 characters. Reason: a missing file must not turn the whole report into a 422.
- **Calling the endpoints from a run is 4.9's job** (the run pipeline): 4.4 stops at the contract bodies and the endpoints, as the coordinator scoped it.

## Files changed
- Backend: `store/migrations/00013_flows.sql`, `store/queries/flows.sql` (+ gen), `store/queries/{artifacts,runner}.sql`, `store/flows_test.go`, `store/enums_test.go`, `flow/{flow,flow_test}.go`, `api/{flows,flows_test}.go`, `api/{server,runner_ops}.go`, `artifact/{artifact,artifact_test}.go`, `results/results.go`, `testutil/postgres.go` (`TryExecSQL`)
- Contract: `api/openapi.yaml` (flow paths and schemas), regenerated `api.gen.go`, `runner/client/client.gen.go`, `packages/shared/src/api/schema.d.ts`
- Agent: `src/run/report.ts` + test, `src/explore/contract.test.ts`, `src/explore/{steps,target}.ts` (types equal the contract's), `src/index.ts`
- Docs: api.md, data-model.md, test-agent.md, checklist

## Errors hit
- None new. An unused destructured variable and a prettier diff in `report.test.ts`, both caught by `make check`.

## Open questions
- Should a healed version that keeps passing be approved automatically after some runs? Default now: never, a person approves every version — owner.
- Is healing on by default during replay, or opt-in per repo in `august.yml`? Default for 4.9: on (it only proposes a version for review) — owner.

## Next steps
- 4.9: fetch `GET …/flows`, run each with `runFlow` (healing on), upload artifacts, send `flowRunReport` and, when set, `healedVersion`; upload explored drafts.
- 4.5: coverage per version (`coverage_files`) for impact mode.
- 5.5: flow viewer and approve/export UI on the new endpoints.
