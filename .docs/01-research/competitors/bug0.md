# Bug0

> **TL;DR:** A managed AI QA service at a flat **$2,500/mo** (forward-deployed engineer plus AI agents, up to 500 flows, unlimited runs). It's powered by a source-available Playwright library with caching, auto-healing and multi-model verification (**FSL-1.1-Apache-2.0**). Natural-language steps, cached replay and self-healing. **Threat: medium.** It competes for the "outsource QA" budget, not the developer tool budget. Its library is a reference for cached replay.

| Field | Detail |
|---|---|
| **What it does** | Managed QA: AI agents plan, generate and verify tests, plus a human forward-deployed engineer, release gating and a real-time dashboard (P, pricing page) |
| **Trigger** | GitHub Actions on every PR, smoke tests on merge, scheduled regression (P) |
| **Builds app or needs URL?** | **Needs an environment.** Preview URLs aren't mentioned explicitly (P) |
| **Test types** | Functional E2E, cross-browser. No security. |
| **App types** | Web |
| **Deployment** | Managed SaaS. Open-source engine `bug0inc/qa-agent`: "Playwright library for AI browser regression testing with intelligent caching, auto-healing, and multi-model verification". About 1.35K stars, last push 2026-09-25, license reported by GitHub as NOASSERTION. Vendor says FSL-1.1-Apache-2.0 (P). Some pages name it "Passmark". |
| **Pricing** | **$2,500/mo flat**, month-to-month (about $30K/yr). Up to 500 flows, pro rata above. Runs, AI credits and infra "never billed". 60-day discounted pilot. Enterprise custom (P, bug0.com/pricing, 2026-12-12) |
| **Funding and stage** | Not public in our sources |
| **Notable customers** | Dub, Legora, Novu, Space Runners, Bridgetown (P) |

## Strengths
- Simple flat pricing with no metering anxiety.
- A human in the loop reduces false positives.
- Library is source-available (FSL), with no lock-in claim.

## Limitations
- Managed model: margins and scale are limited by humans. Not self-serve.
- FSL restricts competing use for 2 years, so "open source" is the vendor's label (Quash review, S, competitor-written).

## User complaints
None found on G2 or Reddit. Bug0 publishes many competitor comparison pages, which are biased.

## Relevance to August
Price anchor: **$30K/yr for managed QA with no humans needed on the customer side**. Our Enterprise tier should come in well below that for teams that don't need a human. Their FSL library shows a source-available model can coexist with a paid service.

Sources: [bug0.com/pricing](https://bug0.com/pricing), [Bug0 QA agent page](https://bug0.com/p/qa-agent), [GitHub bug0inc/qa-agent](https://github.com/bug0inc/qa-agent), [Quash: Bug0 alternatives (competitor-written)](https://quashbugs.com/blog/bug0-alternatives), [Product Hunt open beta](https://www.producthunt.com/p/self-promotion/bug0-open-beta-meet-your-ai-qa-engineer).
