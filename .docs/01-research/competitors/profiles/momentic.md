# Momentic

> **TL;DR:** A well-funded ($15M Series A, Nov 2025), developer-friendly AI E2E platform. Tests are intent-based YAML in your repo, run from a CLI or cloud, and an agent called "Mo" helps write and fix them. It has transparent usage-based pricing. It needs a running environment URL and has no security testing. **Threat: high** for the "AI E2E in CI" budget. **Low** on sandbox build and self-hosting.

| Field | Detail |
|---|---|
| **What it does** | AI-native E2E testing. Tests are human-readable YAML with natural-language locators and multi-modal assertions, plus AI test selection, failure classification, auto-healing and the "Mo" agent (pricing page, P, 2026-12-12) |
| **Trigger** | CI (any pipeline that can run Node; GitHub Actions and CircleCI recipes), local CLI (`npx momentic run`), cloud runs. GitHub/GitLab integration (P) |
| **Builds app or needs URL?** | **Needs a URL.** Tests run against an environment you provide. We found no evidence that it builds the app. |
| **Test types** | Functional E2E (web and mobile), AI assertions, SMS/OTP and email inbox flows. No SAST or DAST. Visual only through multi-modal assertions. a11y and performance unknown. |
| **App types** | Web; iOS and Android (simulators and emulators) |
| **Deployment** | SaaS. The CLI runs in your CI. Self-hosting is not mentioned. |
| **Pricing** | Usage-based, no seats. **Free $0** (includes $50 usage/mo, 5 concurrent browsers). **Scale $500/mo** ($500 usage, 25 browsers). **Enterprise** custom. Rates: $0.0125 per test step, $0.025 per AI or recovery step, $0.005 per browser-minute, $0.10 per AI test-selection call, $0.39 per result classification, $1.25 per triage/auto-heal call. Retention 30 days (P, momentic.ai/pricing, 2026-12-12) |
| **Funding and stage** | $3.7M seed (FundersClub-led). **$15M Series A** led by Standard Capital with Dropbox Ventures, announced 2025-11-24 (SiliconANGLE, TechCrunch, S). YC company. |
| **Notable customers** | Notion, Quora, Webflow (vendor site); Retool case study (P). Xero and Bilt per third parties (S). |

## Strengths
- Clear, published per-unit pricing. That is rare in this space.
- Tests live in the repo as readable YAML. That suits developers and makes them reviewable in PRs.
- AI test selection (change impact), auto-healing and failure classification are productized and priced.
- Mobile support and OTP/SMS/email inbox handling cover hard auth flows.

## Limitations
- Requires a deployed environment. No sandbox build.
- No security testing.
- Pay-per-AI-call can get expensive in busy pipelines with many failures (classification $0.39 and triage $1.25 per call) (S, market analysis).
- Browser support: secondary reviews say Chromium-only (S, thectoclub, Bug0 review — Bug0 is a competitor).

## User complaints
- Independent reviews are scarce. One aggregator says independent review coverage across major directories is "essentially empty" (S).
- Cost unpredictability from metered AI triage (S, analyst page).
- We found no G2, Reddit or HN complaint threads (searched 2026-12-12).

## Relevance to August
Momentic shows that developers accept usage-based pricing and repo-stored tests. We differ on **building the app**, **self-hosted runs**, **security in the same run**, and **cached replay with no per-step charge**.

Sources: [momentic.ai/pricing](https://momentic.ai/pricing), [SiliconANGLE 2025-11-24](https://siliconangle.com/2025/11/24/momentic-raises-15m-become-ai-era-source-truth-software-quality/), [TechCrunch 2025-11-24](https://techcrunch.com/2025/11/24/momentic-raises-15m-to-automate-software-testing/), [Momentic Retool story](https://momentic.ai/customers/retool), [Bug0 Momentic review (competitor-written)](https://bug0.com/knowledge-base/momentic-review). Full list in [sources](../../sources.md).
