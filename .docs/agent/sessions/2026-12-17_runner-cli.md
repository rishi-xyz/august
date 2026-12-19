---
session: runner-cli (parallel worktree agent)
date: 2026-12-17
status: done
---

# 2026-12-17 — Package the runner CLI (6.1)

## Summary
**Correction (coordinator, 2026-12-19):** only 6.1 was committed. The agent stopped before writing `action/` and the CI `action` job, so the 6.2 decisions below (composite Action, `action/checksums.txt`, example workflow) are the plan for 6.2, not built work.

Gave the `august` CLI its self-hosted command surface (`run`, `validate`, stable exit codes, GitHub annotations), reproducible static release builds with checksums, a release workflow that publishes only on a tag, an agent image with Playwright's headless shell, NOTICE files, and a composite GitHub Action that runs a checksum-pinned CLI release on the customer's runner.

## Decisions
- **`august run` calls `pipeline.Run`, which returns `ErrNotImplemented` (exit 4) for now**: the coordinator scoped the end-to-end pipeline out (it depends on 4.4, 4.7 and 6.3) and made it checklist 4.9. `run` still loads and validates `august.yml` first, so it is useful (and its config errors final) today.
- **Exit codes 0 passed / 1 repository must fix / 2 usage / 3 runner failed / 4 not implemented**: CI must tell "fix your app" from "retry, our runner broke".
- **`-annotate github` writes workflow-command annotations to stdout, escaped** (`%`, CR, LF; plus `:` and `,` in properties): repository text then cannot start a workflow command. stdout because that is where linters write them.
- **`config.LoadFile`** split out of `config.Load` so `-config` reuses the size check and parse (R2).
- **Reproducible builds** (`-trimpath -buildvcs=false -ldflags "-s -w -buildid="`, CGO off, `GOWORK=off`, `-mod=readonly`); `make release` builds twice in different paths and compares. The release workflow rebuilds in every job (amd64 and arm64 machines) and refuses to publish unless all match the first job's checksums.
- **No third-party actions in the release workflow** beyond the already-pinned checkout and setup: docker and gh on GitHub's runners do the rest. Multi-arch images are built natively per arch (`ubuntu-24.04-arm`) and joined with `docker manifest`, so no QEMU and no buildx action.
- **Agent image built from a `pnpm deploy --prod` context**, not the repo root: the local Docker has no buildx (legacy builder), which would send the whole repo with `node_modules`; the agent's dependencies are plain JS, so one deploy serves both arches. Base `node:24-bookworm-slim` pinned by index digest.
- **Composite Action, not Docker or JS** (ADR-0010): the CLI needs the runner's Docker; a container action would need the socket mounted. A bash step needs no bundled `node_modules`.
- **Checksums pinned in `action/checksums.txt`**, not fetched next to the binary; `scripts/release.sh pin` writes them after a release. Until the first release `RUNNER_VERSION` is `unreleased` and the Action asks for `cli-path`.
- **`token` and `llm-api-key` inputs exist but are documented as not used yet** (6.3, 4.9), so customer workflows written now keep working.
- **Example workflow: `pull_request` (never `pull_request_target`), `permissions: contents: read`, checkout of the PR head SHA**, every action pinned by SHA (checkout v7.0.1, upload-artifact v7.0.2, SHAs read with `git ls-remote`).

## Files changed
- `runner/cmd/august/{main,run,validate,repo,github}.go` + tests; `runner/pipeline/`; `runner/config/parse.go` (`LoadFile`)
- `scripts/release.sh`, `Makefile` (release, release-images, test-action), `.github/workflows/release.yml`, `.github/workflows/ci.yml` (job `action`)
- `deploy/images/agent/Dockerfile`; `runner/NOTICE`, `agent/NOTICE`, `action/NOTICE`; `runner/README.md`
- `action/` (action.yml, run.sh, RUNNER_VERSION, checksums.txt, README, test/)
- Docs: ADR-0010, checklist (6.1, 6.2, new 4.9), repo-structure, sandbox, system-overview, github-integration, LICENSE.md

## Errors hit
- none that took more than one attempt.

## Open questions
- The published names (`august-dev/august` releases, `ghcr.io/august-dev/*` images, the Action's Marketplace name): owner, with the product name.
- `deploy/images/{runner,agent}` are proprietary by LICENSE.md although they build the open-source parts: license them Apache-2.0 or move them under `runner/` and `agent/`: owner.
- Third-party licence notices for the binaries' Go dependencies (e.g. a generated `THIRD_PARTY_NOTICES`) before the first public release: owner.

## Next steps
- 4.9: implement `pipeline.Run` (and give it the image references for the release version).
- First release: tag, then `scripts/release.sh pin <version>` and commit.
