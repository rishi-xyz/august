# 0010: Ship the self-hosted runner as a static CLI and a composite Action

- **Status:** accepted
- **Date:** 2026-12-17
- **Deciders:** agent (checklist 6.1, 6.2); the owner may revisit the published names

## Context
Self-hosted mode is our wedge ([positioning](../01-research/strategy/positioning.md)): a customer runs August in their own GitHub Actions job and their code never leaves it ([US-20](../02-product/prd-mvp.md)). The runner is Apache-2.0 ([ADR-0003](0003-open-core-licence.md)). We had to choose how it is distributed and how the Action runs it, without letting anything weaken the trust story.

## Decision
- The runner ships as **static Linux binaries** (amd64, arm64) built reproducibly, with `checksums.txt`, plus two images of the same version: `august-runner` (the CLI, used inside the sandbox) and `august-agent` (the agent with Playwright's Chromium headless shell). Releases are published only by `.github/workflows/release.yml` on a `v*` tag, after builds on different machines match byte for byte.
- The GitHub Action is a **composite** action: one bash step that downloads the pinned release, checks it against checksums **committed in the Action's directory**, and runs it on the job's runner with the runner's Docker.
  `scripts/release.sh pin` writes those checksums only if the published ones equal a local rebuild of the tag. Until the first release the Action pins `unreleased` and needs a `cli-path` input. The step's exit code is the CLI's and is also the output `exit-code` ([action/README.md](../../action/README.md)).
- The CLI's exit codes are a stable contract: 0 passed, 1 the repository must fix something, 2 usage, 3 the runner failed. (4, "not implemented yet", was retired when `run` landed in 4.9; it is not reused.)

## Why
- **Static binary:** one file, no runtime, works on any Linux runner; reproducible builds let anyone check that a release matches the source.
- **Composite, not a Docker container action:** the CLI must start sandbox containers on the runner's Docker. Inside a container action it would need the host's Docker socket mounted: Docker-in-Docker for no isolation gain. Composite keeps the checkout, secrets and containers on the runner, needs no Node runtime or bundled dependencies to audit, and keeps the logic in a short testable script.
- **Checksums pinned in the repository** rather than fetched next to the binary: a compromised release asset or download path cannot pass verification.
- **Distinct exit codes** let CI tell "fix your app" (1) from "our runner broke, retry" (3).

## Consequences
- **Good:** auditable, small attack surface, no secrets leave the runner, a reproducibility gate before every release.
- **Trade-offs:**
  - Linux runners only (the sandbox needs Docker); macOS and Windows runners are refused with a clear message.
  - Every release needs a follow-up commit that pins its checksums into `action/` (`scripts/release.sh pin`, which rebuilds the release to check it).
  - Builds of the agent image run per architecture on native runners (`ubuntu-24.04-arm`), which public repositories get for free.

## Alternatives considered
- **JavaScript action** (as first sketched in the [system overview](../03-architecture/system-overview.md)): needs a bundled `dist/` with its dependencies committed, and buys nothing a 90-line script can't do.
- **Docker container action:** see above.
- **Download and trust the release's own `checksums.txt`:** verifies integrity in transit only, not authenticity.
