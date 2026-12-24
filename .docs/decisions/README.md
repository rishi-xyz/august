# Decisions (ADRs)

> **TL;DR:** one file per lasting decision: what we chose, why, and what we gave up. Never edit an accepted ADR's decision. Write a new ADR that supersedes it.

File name: `NNNN-short-title.md`. Copy [0000-template.md](0000-template.md).

| ADR | Decision | Status |
|---|---|---|
| [0001](0001-go-backend.md) | Go for the backend, not Rust | accepted |
| [0002](0002-ts-playwright-agent.md) | In-sandbox test agent is TypeScript + Playwright | accepted |
| [0003](0003-open-core-licence.md) | Open core: Apache-2.0 runner, paid control plane | accepted |
| [0004](0004-postgres-river-queue.md) | Postgres + River job queue, no Redis in MVP | accepted |
| [0005](0005-sandbox-providers.md) | Sandbox providers behind one interface; Docker + gVisor first | accepted |
| [0006](0006-commit-policy.md) | Commit after every task via script, one-line message | accepted |
| [0007](0007-ai-suggests-never-commits.md) | Product AI suggests fixes, never commits | accepted |
| [0008](0008-migrations-goose.md) | Schema migrations with goose, run as a separate job | accepted |
| [0009](0009-rootless-buildkit-builds.md) | Build customer images with rootless BuildKit inside the sandbox | accepted |
| [0010](0010-self-hosted-cli-and-action.md) | Ship the self-hosted runner as a static CLI and a composite Action | accepted |
| [0011](0011-cloud-job-containers.md) | Cloud runs start as job containers with the Docker socket | accepted |
| [0012](0012-model-providers.md) | Any model provider that serves the Messages API; Claude by default | accepted |
