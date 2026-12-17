---
session: test-runner (parallel agent, worktree agent-a25edd9f1e16d9052)
date: 2026-12-17
status: done
---

# 2026-12-17 — 4.6 existing test runner (JUnit/TAP)

## Summary
The repository's own suites (`august.yml` `tests:`) now run in the sandbox after boot (`runner/suites`), and their JUnit XML or TAP reports (`runner/report`) become tests-phase findings with stable fingerprints and a phase event with counts. Config gains `tap` and a per-suite `timeout`; `boot.Result` exposes the app image and environment.

## Decisions
- **Suites run like setup commands, through `Exec` in an idle container from the app image** (not as the container's main process like `boot.runOne`): the report must be copied out afterwards, and Docker resolves a relative `CopyOut` path from `/`, not the working directory. A first `Exec` deletes any file at the report path and prints `pwd`; the report is read at `pwd` + path. Removing the container ends a timed-out command, which `Exec` alone cannot kill.
- **A stale report is deleted before the run:** a report committed to the repository or left by the build would otherwise pass for this run's when the command crashes. `TestRun` covers it (a committed `reports/stale.xml`).
- **Same environment as setup plus `CI=true` and `AUGUST_APP_URL`:** suites are customer code like setup, and integration tests need the app's URL. `CI=true` keeps runners such as `react-scripts test` out of watch mode; `app.env` may override it.
- **Severity mapping** (table in test-phases.md): failing test = `bug` high, because a new failure should fail the run and a pre-existing one keeps its fingerprint and does not; flaky = `flaky` low; no results (timeout, missing or unreadable report) = `blocker` high, so a broken suite never looks like a pass; no report and non-zero exit = `bug` high; all tests pass but non-zero exit = `bug` medium with confidence 0.5 (coverage thresholds and lint steps are common and not test failures).
- **Fingerprint = suite + class (or enclosing suites) + name**, normalized (whitespace, memory addresses, trailing `(12ms)`). Never the message, trace, line or timing, which change between runs. Pinned by a test with a value computed by `sha256sum`, so a refactor cannot silently re-key every known failure. `result.Fingerprint` is the shared helper; `Blocker.Fingerprint` now uses it with identical bytes (also pinned).
- **Leaves only for TAP subtests:** a parent stands for its children, and is reported itself only when it fails with no failing child (a subtest plan not met). A failing `TODO` counts as skipped, as TAP says.
- **Duplicate test cases merge;** failing and passing copies make the test flaky (retries in jest/pytest), as do Surefire's `flakyFailure`/`flakyError`.
- **Hostile reports:** `DOCTYPE` refused outright (Go's decoder already expands no entities; refusing makes it explicit and tested), 64 MiB read cap that errors rather than truncates (a cut report must not look complete), 100k cases, depth 64, 16 KiB per text field and 8 MiB of text in total, passing tests' text dropped. No new dependencies: `encoding/xml` streaming and a hand-written TAP reader (the YAML block is kept as text; only `message`/`error`/`location` are picked out).
- **At most 200 per-test findings per phase,** sorted so the same ones are listed every run; the rest of a suite's become one "N more" finding. A run carries at most 1000 findings and other phases need room.
- **API limits are in bytes:** rune budgets were chosen for four-byte runes, and `TestFindingsFitTheAPI` builds worst-case findings to check title ≤ 300, detail ≤ 20000, repro step ≤ 1000 bytes.
- **No OpenAPI change:** `NewFinding` and `RunnerEvent.summary` were enough.
- **Suites run one after another,** not in parallel: they share the sandbox budget with the app and each may be heavy.

## Files changed
- `runner/report/`: `Parse`, JUnit and TAP parsers, fixtures (written by hand) and tests.
- `runner/suites/`: `Run` (sandbox), findings mapping, tests (mapping without Docker; `TestRun` boots a real app).
- `runner/result`: `Fingerprint`, `CodeBlock` (fenced block whose fence outlasts any backtick run).
- `runner/boot/boot.go`: `Result.Image`, `Result.Env`.
- `runner/config`: `tap` format (from `report.Formats`), `tests[].timeout`, doc comments (schema regenerated).
- Docs: test-phases.md (new section), config-spec.md, sandbox.md, checklist.

## Mutation checks
20 mutations, all killed: DOCTYPE refusal, error-on-overflow reader, dropping a passing test's text, the total text budget, both depth limits, TAP TODO, TAP parent/leaf rule, Surefire flaky, fingerprint without message, whitespace/addresses/durations normalization, flaky merge, stable sort under the budget, exit-code finding, location prefix check, detail byte budget, stale-report deletion, `AUGUST_APP_URL`.

## Errors hit
- none logged. `make test` once failed on a Docker Hub 500 during a busybox pull in `runner/boot` (transient, passed on rerun).

## Open questions
- Whether "all tests passed, non-zero exit" should be medium (now) or high: owner.
- Detection does not propose `tests:` yet (test-phases.md said "configured or detected"; the row now says "configured"): a later checklist item if wanted.

## Next steps
- The run orchestrator (not built yet) calls `suites.Run` after `boot.Boot`, in parallel with the static/dynamic security phases, and posts `Outcome.Event` and `Outcome.Findings`.
