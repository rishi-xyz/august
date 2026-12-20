---
session: impact-mode (parallel agent, worktree agent-a13097a16260e5b28)
date: 2026-12-19
status: done
---

# 2026-12-19 — Checklist 4.5: impact mode, diff → affected flows

## Summary
Built impact mode in three parts. The agent records browser coverage per flow run (`agent/src/run/coverage.ts`, `runFlow({ coverage: true })`): Chromium block coverage mapped through source maps to the sources that ran. The control plane stores a passed replay's coverage on the version (`coverage_files`, already in `00001`, so no migration) and serves it with the replay list. The runner diffs base..head (`repo.Diff`), resolves coverage sources to repository files (`impact.Resolve`) and picks the flows to replay (`impact.Select`, `impact.All`). The run pipeline (4.9) wires these together. `make check test` passes.

## Decisions
- **Any change the rules can't map runs every flow.** A modified or deleted file that no flow covers and that isn't inert (docs, tests, CI) runs everything. Reason: browser coverage can't see server code or CSS, and skipping a flow wrongly misses a bug, while running one needlessly only costs time. Until server coverage lands, impact mode narrows the run only for client-side changes (see Next steps).
- **An added file selects nothing unless it is global or a new page.** Reason: existing pages reach a new module only through an importer, which the diff modifies too. Added files that a framework loads by convention are the exception: migrations, `middleware.*` and Next.js `layout`/`template`/`loading`/`error`/`not-found` run every flow. New Next.js pages become `NewRoutes`, the targets for 4.9's explore.
- **Coverage is resolved in the runner, not the agent or the backend.** Reason: only the runner has the checkout. The agent reports raw source-map names, `impact.Resolve` matches each one by its longest trailing path suffix against `git ls-files`, and all files tied for the longest match count. Over-matching only ever selects more flows.
- **Only a passed `replay` run replaces a version's coverage.** Reason: only a replay runs exactly the version's steps, and only a passed one ran all of them. Heal and failed runs leave the coverage alone. A run that sent no `coverage_files` changes nothing; one that sent `[]` clears the coverage, so the flow then always runs.
- **A flow with no coverage always runs.** This covers new approvals, healed versions and apps without source maps. Reason: the safe fallback, and the flow's next passed replay fills the coverage in.
- **Default smoke set: the 3 flows covering the most files**, ties broken by slug. Used only when neither `august.yml` `flows.smoke` nor the flows' `smoke` flag names any. Reason: the docs say "default 3 flows". The broadest flows are the best proxy for the core journeys.
- **Diff the two trees directly** (`git fetch --depth=1 <base>`, `git diff --name-status --no-renames base head`), with no merge base. Reason: the clone is shallow, and when the base has moved on, the tree diff can only add files, which is safe. A rename counts as a delete plus an add, so the old path's flows are selected.
- **A script with no source map counts by its URL path.** Reason: Vite dev servers serve sources at their repository paths. A production bundle without maps resolves to nothing, so its flow has no coverage and always runs.
- **Source maps are read only from the app's origin**, through the page's request context, up to 50 MB. Recording coverage never fails a flow.
- **`@jridgewell/sourcemap-codec`** (1.6.0, already in the lockfile through vitest) decodes mappings. Reason: it's a small, standard VLQ decoder, and nothing in the repo did this already.
- **`repo.git` now returns stdout**, and its error message uses stderr only. Reason: `Diff` and `TrackedFiles` parse git's output. Failures keep the `ErrClone` wrapping and token redaction.

## Files changed
- Contract: `api/openapi.yaml` (`CoverageFiles`; on `ReplayFlow`, `FlowVersion` and `FlowRunReport`), regenerated `api.gen.go`, `client.gen.go`, `schema.d.ts`
- Backend: `store/queries/flows.sql` (+gen: `ListReplayFlows` returns coverage, `SetFlowVersionCoverage`), `flow/flow.go` (`Run.Coverage`, stored in `Record`), `api/flows.go`, `api/flows_test.go` (`TestFlowRunCoverage`)
- Runner: `impact/{impact,files,resolve,impact_test}.go` (new), `repo/diff.go` + test (new), `repo/clone.go` (`git` returns stdout), `repo/clone_test.go` (the origin repo's second commit adds and deletes), `config/config.go` (`Flows.ImpactEnabled`)
- Agent: `src/run/coverage.ts` + test (new), `src/run/run.ts` (`coverage` option and result), `src/run/report.ts` (`coverageFiles`), `src/explore/testapp.ts` (`/bundle`, `/app.js` with a source map), `src/index.ts`, `package.json`
- Docs: test-agent.md (Built in 4.5), data-model.md, api.md, repo-structure.md, checklist

## Errors hit
- None new. `cyclop` flagged `Select` (split out `affected`), and typescript-eslint flagged three assertions in `coverage.ts`. `make check` caught both.

## Open questions
- Should coverage come only from runs on the default branch? Default: any passed replay, PR runs included. A PR's coverage can differ slightly from main's. Mostly that is safe, because an unmapped file runs everything. The exception: when some other flow still covers the file, this flow is left out. — owner
- Default smoke set when none is configured: currently the 3 broadest flows (PRD open question on the size). — owner
- Should the 4.9 explore budget for `NewRoutes` count against `flows.explore.max_flows`? Proposed: yes. — owner

## Next steps
- 4.9 wiring:
  - **Which flows run:**
    - Impact on (`cfg.Flows.ImpactEnabled()`) and the run has a `base_sha`: `changes := repo.Diff(ctx, src, dir, base)`, then `impact.Select(changes, flows, cfg.Flows.Smoke)`.
    - Otherwise: `impact.All(flows, reason)`.
    - Replay `sel.Run`. List `sel.Skipped` in the report as skipped by impact mode. Explore `sel.NewRoutes`.
  - **Coverage:** run each replay with `runFlow({ coverage: true })`. Resolve `result.coverage` with `impact.Resolve(result.coverage, repo.TrackedFiles(…))` and pass the files to `flowRunReport(…, coverageFiles)`.
- Server coverage, when the stack supports it (`NODE_V8_COVERAGE`, `coverage.py`, `go build -cover`), merged into the same `coverage_files`. Until then, most server-side changes run every flow.
- Import-graph heuristics for files no flow covers (docs, step 3) could narrow "run everything" further.
