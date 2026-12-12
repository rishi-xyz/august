# August — project docs

> **TL;DR:** August (codename; final name TBD) is an AI testing platform for GitHub repos. On every push it builds and runs the app in a throwaway sandbox, tests it end to end in a real browser, runs security checks, and reports to the PR. This folder holds the vision, the market research, and (later) product, architecture and engineering docs.

Last updated: 2026-12-12.

## Index

| Section | Status | Contents |
|---|---|---|
| [00 — Vision](00-vision/product-vision.md) | Done | Problem, vision, pipeline in plain words, principles, long-term scope |
| 01 — Research | Done | See the table below |
| 02 — Product | Planned — not yet written | PRDs, MVP phases, user stories |
| 03 — Architecture | Planned — not yet written | System design, sandbox runtime, data model |
| 04 — Frontend | Planned — not yet written | Landing page and web app (Next.js, TypeScript, Tailwind) |
| 05 — Security | Planned — not yet written | Threat model, sandbox isolation, data handling |
| [06 — Engineering](06-engineering/coding-rules.md) | Rules done; "proposed" defaults await owner confirmation | Coding rules R1–R5 and how each is enforced |
| [Code index](code-index/index.md) | Live (empty until code exists) | Every function: what it does, where it's defined and used. Read it before writing code |
| [Errors](errors/errors.md) → [learned rules](errors/learned-rules.md) | Live | Error log. Repeated errors become enforced rules |
| [Sessions](sessions/README.md) | Live | One note per agent session and compaction, with the decisions made |
| 07 — Ops | Planned — not yet written | Deployment, monitoring, on-call, cost controls |

## 01 — Research

| Doc | What it answers |
|---|---|
| [Market overview](01-research/market-overview.md) | Market size, why now, buyer personas, how teams test today |
| [Competitors](01-research/competitors.md) | Summary table of every player, with links to profiles |
| [Competitor profiles](01-research/competitors/) | One page per key competitor, plus group pages and the Octomind case study |
| [Feature matrix](01-research/feature-matrix.md) | Who does what, in one table |
| [Positioning](01-research/positioning.md) | Hypotheses tested, ICP, positioning, differentiators, what not to build, landing copy |
| [Pricing analysis](01-research/pricing-analysis.md) | Competitor pricing, proposed tiers, cost per run and margins |
| [Risks](01-research/risks.md) | Hard problems and mitigations |
| [Go-to-market](01-research/go-to-market.md) | Channels, design partners, validation experiments |
| [Sources](01-research/sources.md) | Every URL used, with access date and primary/secondary tag |

## Headline findings (Dec 2026)

1. **"Build the app from the repo" is no longer unique.** CodeRabbit Verify (public beta 2026-11-18), Ito, and Aikido Deploy's Sandbox Testing all build PRs in their own sandboxes. Most other AI QA tools still need a preview URL.
2. **No tool we found does all of these in one PR run:** sandbox build, browser QA, and security. Every sandbox-building competitor we found is **cloud-only**. That makes a self-hosted runner our strongest wedge.
3. **The market is crowded and losing players.** Octomind (Apr 2026), Bugster (May 2026), Tusk (Jun 2026) and DogQ (Sep 2026) shut down. TesterArmy's hosted product is winding down, and the team moved to an Apache-2.0 open-source framework, `e2e`, which raised an $8M seed.
