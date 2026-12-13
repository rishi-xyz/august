# 03 · Architecture

> **TL;DR:**
> - A Go control plane (API + worker) orchestrates runs.
> - An open-source Go runner boots the customer's app in a sandbox, and a TypeScript + Playwright agent tests it from a **separate** container.
> - Postgres holds state and River queues jobs ([ADR-0004](../decisions/0004-postgres-river-queue.md)). S3 (SeaweedFS locally) holds artifacts. Next.js is the dashboard.
> - The same runner works in our cloud and on customer CI.

| Doc | What it answers |
|---|---|
| [system-overview.md](system-overview.md) | Components, trust boundaries, how a run flows through the system |
| [repo-structure.md](repo-structure.md) | Monorepo layout, open vs closed modules, generated code |
| [control-plane.md](control-plane.md) | Go API and worker: packages, the run state machine, the job design |
| [sandbox.md](sandbox.md) | Sandbox provider interface, Docker + gVisor, networking, the boot process |
| [test-agent.md](test-agent.md) | AI agent: exploration, flow model, cached replay, self-healing, impact mode, LLM gateway |
| [test-phases.md](test-phases.md) | Each phase of a run: inputs, tools, outputs, the normalized result format |
| [data-model.md](data-model.md) | Postgres schema (ER diagram + tables) |
| [api.md](api.md) | REST API, auth, webhooks, the runner protocol |
| [github-integration.md](github-integration.md) | GitHub App permissions, events, Checks, PR comments, the Action |
| [config-spec.md](config-spec.md) | The `august.yml` schema with examples |

Status: draft v1, 2026-12-12. ADR-0004 and ADR-0005 are *proposed* until the owner reviews this section.
