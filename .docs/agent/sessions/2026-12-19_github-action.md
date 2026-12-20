---
session: github-action (parallel worktree agent)
date: 2026-12-19
status: done
---

# 2026-12-19 — GitHub Action wrapper (6.2)

## Summary
Built `action/`: a composite Action whose one bash step (`run.sh`) downloads the `august` release pinned in `RUNNER_VERSION`, checks it against the committed `checksums.txt`, and runs `august <command> -annotate github`. The CLI's exit code is both the step's result and the output `exit-code`. Added an offline test harness (`make test-action`, part of `make test`), `make lint-sh` (shellcheck), and a CI job `action` that also runs the real `action.yml`. `scripts/release.sh pin` now checks the published checksums against a local rebuild before it pins them. Follows the plan in [2026-12-17_runner-cli](2026-12-17_runner-cli.md).

## Decisions
- **The design planned in the 6.1 note, as written**: a composite Action (ADR-0010), checksums pinned in the repository, `unreleased` plus a required `cli-path` until the first release, `token` and `llm-api-key` accepted but not used yet, an example workflow on `pull_request` with `contents: read`, the PR head SHA and SHA-pinned actions (checkout v7.0.1 `3d3c42e…`, upload-artifact v7.0.2 `cf430e0…`, read with `git ls-remote`).
- **New input `command` (`run` or `validate`, default `run`)**: `run` exits 4 until checklist 4.9, so `validate` is the only thing the Action can do usefully today, and it stays useful as a cheap config check later.
- **`pin` compares the published `checksums.txt` with a local rebuild of the tag** before pinning: builds are reproducible, so this makes the pinned values authentic, not just copied from the same origin as the binary (the ADR's own argument against trusting a release's checksums).
- **The Action's own failures use the CLI's codes**: 2 for a wrong input or platform (not Linux, unknown arch, `unreleased` without `cli-path`), 3 when the download fails or doesn't match. CI can still tell "fix your workflow" from "retry".
- **Secrets**: `token` and `llm-api-key` are masked line by line (escaped, since a mask is one workflow command) before anything else prints, and their `INPUT_*` variables are unset before the CLI starts. `token` reaches the CLI as `AUGUST_TOKEN`; `llm-api-key` is dropped until 4.9 names its variable. Every message built from an input is escaped like `runner/cmd/august/github.go`, so an input can't start a workflow command (tested).
- **New input `api-url` (→ `AUGUST_API_URL`)**, added after rebasing onto 6.3 (4781944): the CLI now requires it with `AUGUST_TOKEN` and has no default, so without the input a `token` would always end in exit 2. `token` is therefore documented as checked now, uploading with 4.9, rather than "not used yet". A test checks that a malformed token ends in exit 2 and is never printed.
- **`AUGUST_RELEASE_URL` overrides the download base** (a mirror, or `file://` in the tests), in both `run.sh` and `release.sh pin`. It can't weaken verification: the pinned checksum still applies. curl is limited to https and file, redirects to https.
- **The release URL's placeholder (`august-dev/august`) is written in both `run.sh` and `release.sh`**: the Action must work on its own (it may move to its own repository for the Marketplace), so it can't read `scripts/`. Both change together when the product is named.
- **shellcheck is not pinned in `tools/`** (it is Haskell, not Go): `make lint-sh` uses the one on PATH, and CI installs Ubuntu's if the image lacks it. It covers only `action/` so far; `scripts/` and `.githooks/` were not checked in this session. Not in `make check`, because the pre-commit gate would then fail on machines without shellcheck.
- **CI job `action` runs `uses: ./action` twice** with a CLI built from the commit: `validate` (expects `exit-code` 0) and `run` with `continue-on-error` (expects 4). The harness covers the rest offline; `make test` already runs it in the `check` job, so `action` doesn't repeat it.

## Files changed
- `action/action.yml` (inputs `command`, `working-directory`, `config`, `report-dir`, `token`, `api-url`, `llm-api-key`, `cli-path`; output `exit-code`), `action/run.sh`, `action/RUNNER_VERSION` (`unreleased`), `action/checksums.txt` (empty), `action/README.md`, `action/NOTICE`
- `action/test/run_test.sh`, `action/test/fixtures/{valid,invalid}/august.yml`
- `scripts/release.sh` (`pin` verifies against a rebuild; `AUGUST_RELEASE_URL`), `Makefile` (`test-action` in `test`, `lint-sh`), `.github/workflows/ci.yml` (job `action`)
- Docs: ADR-0010, `github-integration.md`, `repo-structure.md`, `system-overview.md`, `runner/README.md`, checklist (6.2)

## Errors hit
- none that took more than one attempt. Auto mode refused to run a shellcheck v0.12.0 binary downloaded into the scratchpad (checksums matched GitHub's asset digests), so `run.sh` and `run_test.sh` have **not been through shellcheck locally**; CI's `action` job is their first shellcheck run.

## Open questions
- Published names: the Action's repository and Marketplace listing (`august-dev/action` is a placeholder, like `august-dev/august`), and whether the Action stays in this monorepo or is mirrored to its own repository, as the Marketplace requires an `action.yml` at a repository root: owner.
- Pin shellcheck (a checksum-verified download into `bin/`, like the Go tools) and extend `lint-sh` to `scripts/` and `.githooks/`: owner, since running a downloaded binary needs their approval in this setup.

## Next steps
- 4.9: once `august run` works, the `llm-api-key` input gets its variable, and the Action can report through a Check and PR comment (then the example needs `checks: write` and `pull-requests: write`).
- 4.9: uploads start through `AUGUST_TOKEN`/`AUGUST_API_URL`; nothing to change in the Action.
- First release: tag, `scripts/release.sh pin vX.Y.Z` on the tag, commit; then `cli-path` becomes optional.
