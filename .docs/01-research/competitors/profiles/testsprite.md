# TestSprite

> **TL;DR:** A Seattle-based autonomous testing agent with an **MCP server** that plugs into Cursor, VS Code, Windsurf and Claude Code. It generates and runs frontend and backend tests, auto-tests GitHub PRs and self-heals. It has cheap self-serve tiers ($19–69/mo) and claimed rapid user growth. $6.7M seed (Oct 2025). **Threat: medium.** It's strong with individual devs and vibe-coders. Single-tenant deployment is Enterprise-only.

| Field | Detail |
|---|---|
| **What it does** | AI agent plans, generates, runs and heals UI and backend/API tests. Chat, CLI and IDE plugin (P, pricing page) |
| **Trigger** | IDE through MCP, GitHub PR auto-test (repo limits per tier), scheduled runs and monitoring (P) |
| **Builds app or needs URL?** | **Needs a running app** (local or deployed). No evidence of a sandbox build. |
| **Test types** | Frontend E2E, backend/API ("advanced backend testing" from Starter). No security. |
| **App types** | Web, API |
| **Deployment** | SaaS. "Your own single-tenant deployment" on Enterprise. CLI can run in your CI (P) |
| **Pricing** | **Free** (150 credits/mo, 1 repo PR auto-test). **Starter** $0 first month then $19/mo (400 credits). **Standard $39/mo** (800). **Pro $69/mo** (1,600). **Enterprise $199+/mo** (from 10 seats, 5,000+ credits). Yearly billing saves 35%. Credit unit not defined on the page (P, 2026-12-12) |
| **Funding and stage** | $1.5M pre-seed (Nov 2024). **$6.7M seed led by Trilogy Equity Partners** (about Oct 2025), $8.1M total (GeekWire, S) |
| **Notable customers** | Not found. Claims 35K+ developers after TestSprite 2.0 and the MCP launch (S) |

## Strengths
- Very low entry price and an IDE/MCP-first workflow that rides the coding-agent wave.
- Covers backend/API tests as well as UI.

## Limitations
- Undefined credit unit, so costs are hard to predict.
- No sandbox build or security testing.
- Enterprise features (SSO, single-tenant) are gated.

## User complaints
None found on G2 or Reddit in our searches. TestSprite publishes many competitor comparison pages, which are biased.

## Relevance to August
Shows that **MCP and coding-agent integration** is a strong distribution channel: coding agents call the tester. We should ship an MCP endpoint early. Their low price points pressure our Team tier.

Sources: [testsprite.com/pricing](https://www.testsprite.com/pricing), [GeekWire seed](https://www.geekwire.com/2025/seattle-startup-testsprite-raises-6-7m-to-become-testing-backbone-for-ai-generated-code/), [TestSprite seed blog](https://www.testsprite.com/blog/building-the-testing-backbone-announcing-our-seed-round), [PR Newswire pre-seed](https://prnewswire.com/news-releases/testsprite-announces-1-5-million-pre-seed-funding-to-lead-the-next-wave-of-testing-for-genai-developed-software-302306106.html).
