# August: project docs

> **TL;DR:** August (a codename; the final name is TBD) is an AI testing platform for GitHub repos. On every push it builds and runs the app in a throwaway sandbox, either in our cloud or on the customer's own CI runner. It tests the app end to end in a real browser, runs security checks and reports to the PR. This folder holds everything we decide and learn. **The work queue is [checklist.md](checklist.md).**

Last updated: 2026-12-12.

## Folder structure
```
.docs/
  README.md            ← you are here
  checklist.md         ← master task list; tick boxes as tasks are committed
  00-vision/           ← problem, vision, principles
  01-research/         ← market, competitors, analysis, strategy (positioning, pricing, GTM, risks)
  02-product/          ← PRD, user flows, roadmap                      (checklist 0.7)
  03-architecture/     ← system design, sandbox, agent, data, API      (checklist 0.8)
  04-frontend/         ← landing, auth/RBAC, dashboard specs           (checklist 0.10)
  05-security/         ← threat model                                  (checklist 0.9)
  07-ops/              ← local dev, deployment, observability          (checklist 0.11)
  rules/               ← ALL rules: workflow (R1–R4, R6), coding (R5 + defaults), learned rules
  decisions/           ← ADRs: one file per lasting decision
  agent/               ← agent working memory: code index, error log, session notes
```

## Index
| Section | Status | Contents |
|---|---|---|
| [Checklist](checklist.md) | Live | Every phase and task, from foundation to beta |
| [00 · Vision](00-vision/product-vision.md) | Done | Problem, vision, the pipeline in plain words, principles, long-term scope |
| [01 · Research](01-research/README.md) | Done, confirmed by owner | Market, competitors, feature matrix, positioning, pricing, risks, go-to-market, sources |
| 02 · Product | Planned | PRD, MVP user stories, user flows, roadmap |
| 03 · Architecture | Planned | System design, sandbox runtime, AI agent, data model, API |
| 04 · Frontend | Planned | Landing page and web app (Next.js, TypeScript, Tailwind) |
| 05 · Security | Planned | Threat model, sandbox isolation, data handling |
| 07 · Ops | Planned | Local dev, deployment, monitoring, cost controls |
| [Rules](rules/README.md) | Live, mandatory | R1–R6, coding rules per language and topic, learned rules |
| [Decisions](decisions/README.md) | Live | Architecture decision records (ADRs) |
| [Agent memory](agent/README.md) | Live | Code index, error log, session and compaction notes |

## Confirmed decisions (owner, 2026-12-12)
1. **Positioning:** "the PR check that runs your real app, on your own runner if you want". Building from the repo alone is no longer unique: CodeRabbit Verify launched it on 2026-11-18, cloud-only.
2. **Open core:** an Apache-2.0 runner; the control plane, dashboard and hosted sandboxes are paid.
3. **Pricing direction:** Free (OSS runner + **10 cloud runs/month**) / Team $299/mo / Enterprise from about $25K/yr.
4. **Scope v1:** web apps on GitHub. Stack: Go backend, Next.js + TS + Tailwind frontend, TS + Playwright test agent.
5. **AI suggests, never commits.**

Details and reasons: [session notes](agent/sessions/README.md) and [decisions](decisions/README.md).
