# Roadmap

> **TL;DR:** six milestones to a paid beta. Each milestone maps to [checklist](../checklist.md) phases and has a demo-able exit check. Estimates assume one to two engineers with AI agents.

| Milestone | Checklist | Estimate | Exit check (demo) |
|---|---|---|---|
| **M0 Foundation** | Phase 0 | 1 wk | All docs written; architecture reviewed by the owner |
| **M1 Skeleton** | Phase 1 | 1–2 wk | `make check` green on a clean clone; CI green; `docker compose up` brings up Postgres, SeaweedFS (local S3) and Mailpit |
| **M2 First run** | Phases 2–3 | 3–4 wk | A push to a sample Next.js + Postgres repo creates a run, the app boots in a sandbox, existing tests run, and a Check appears on the PR |
| **M3 AI flows** | Phase 4 | 3–4 wk | The sample app's flows are explored and screenshotted, approved flows replay with no LLM calls, impact mode picks the right flows, and security scans report |
| **M4 Dashboard** | Phase 5 | 2–3 wk | Landing page live; sign up → org → connect repo → watch a run → open the flow viewer, all in the browser |
| **M5 Self-hosted** | Phase 6 | 1–2 wk | The same sample run works through the GitHub Action on a GitHub-hosted runner with a BYO key |
| **M6 Beta** | Phase 7 | 4+ wk | 5 design partners, with G1–G4 from the [PRD](prd-mvp.md) measured; Stripe billing on |

## After beta (ordered by research signal)
1. Visual baselines + a11y depth
2. API/contract testing
3. GitLab
4. Firecracker isolation for multi-tenant scale
5. SSO/SCIM/audit log (when the first enterprise deal needs it)
6. Mobile (Android emulator)
7. Desktop (Electron)
