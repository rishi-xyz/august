# Ranger

> **TL;DR:** A General Catalyst-backed ($8.9M, Jan 2025) "always-on AI QA platform". AI web agents explore apps and generate **Playwright** tests, reviewed by human QA experts (per its funding post, General Catalyst and job posts). It's newly positioned around **coding agents**: `ranger go` verifies features while the agent builds, with screenshots, recordings and traces attached to PRs. **Threat: medium.** It's closest to us on the "verification for coding agents" narrative, but it's service-assisted and needs a running app.

| Field | Detail |
|---|---|
| **What it does** | Browser testing on command (`ranger go`), verification during development, test selection before deploys, failure triage, self-maintaining suites, hundreds of parallel browsers (P, ranger.net) |
| **Trigger** | CLI and coding-agent loop, PRs and deploys (P). Exact triggers not specified |
| **Builds app or needs URL?** | **Needs a running app.** No evidence of a sandbox build |
| **Test types** | E2E, feature verification. Security not mentioned |
| **App types** | Web |
| **Deployment** | SaaS. Self-hosting not mentioned |
| **Pricing** | Not public |
| **Funding and stage** | **$8.9M over 2 rounds** led by General Catalyst and XYZ (Jan 2025, P blog). Hiring "forward-deployed test engineers" (S, job boards) |
| **Notable customers** | Clay, Tennr, Hadrian, Suno, Delphi, Yurts, Upside, Rogo (P) |

## Strengths
- Coding-agent workflow: the agent fixes, Ranger re-verifies. Strong startup logos. Human QA review lowers noise.

## Limitations
- Human-in-the-loop costs. No public pricing. No sandbox build or security.

## User complaints
None verified. One aggregator claimed a large customer churned, but it's unverified, so we ignore it.

## Relevance to August
The "verify what the agent built" loop is where the market is heading. We should expose the same loop through MCP and CLI, but stop at suggestions (no auto-fix loop) per our principles.

Sources: [ranger.net](https://www.ranger.net/), [Ranger raises $8.9M](https://www.ranger.net/post/ranger-raises-8-9m-to-find-bugs-faster), [General Catalyst](https://generalcatalyst.com/stories/our-investment-in-ranger-2), [Lever job post](https://jobs.lever.co/ranger/38ef5184-0c8a-4980-836f-95e23e83ae7d).
