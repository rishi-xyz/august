# Ito — "runtime code review"

> **TL;DR:** Ito "**builds and runs a real, single-use copy of your app from source**" for every PR, runs the **impacted flows** (frontend and backend together), and attaches a failing test to anything that breaks. It supports test credentials including MFA, is SOC 2 Type II, and has zero data retention. Product Hunt launch around Aug 2026, at **$40/mo after 100 free reviews** (S). **Threat: high.** It's nearly our exact pitch (hypotheses a and c), minus self-hosting, security scanning and a deep dashboard.

| Field | Detail |
|---|---|
| **What it does** | Reads the diff and PR description, builds a targeted test plan, builds the app in an isolated sandbox, navigates like a user, exercises backend logic and DB writes, and re-runs on fix pushes (P, ito.ai) |
| **Trigger** | PR opened; push re-runs (P) |
| **Builds app or needs URL?** | **Builds it from source** (P). DB, seed and env handling not described |
| **Test types** | Functional E2E, backend logic, visual/UI regressions (video replay), "service authorization" and "authentication" bugs, concurrency, failure handling. a11y and performance not mentioned. No SAST/SCA |
| **App types** | Web. "Framework agnostic" (React, Vue, Next.js, Rails, Django) (P) |
| **Deployment** | SaaS. SOC 2 Type II, SSO, audit logs, zero data retention, "never stores your code" (P). Self-hosting not mentioned |
| **Pricing** | Product Hunt: first 100 reviews free with no card, then **$40/mo** (S). Site: no card required (P) |
| **Funding and stage** | EveryDev lists $5.0M (Hack VC, DCVC; seed May 2023), unverified (S) |
| **Notable customers** | Testimonials from DoltHub, Truemed, CNaught, Inkeep, Temi (P) |

## Strengths
- Exactly the "build from source plus impacted flows" wedge, with backend and DB coverage.
- Enterprise posture (SOC 2, zero retention) aimed at financial services, healthcare and defense.
- Very low entry price.

## Limitations
- Cloud-only as far as we can tell.
- No security scanning, no a11y or performance checks.
- Vendor stats are inconsistent ("50% fewer regressions" vs "70% fewer" on the same page).
- Small company. Little public information.

## User complaints
None found.

## Relevance to August
Together with [CodeRabbit Verify](coderabbit-verify.md), Ito shows the core idea is validated and contested. Ito's "zero data retention" pitch goes after the same trust concern our self-hosted runner targets. We need to be clearly better on **self-hosting, security, existing tests and dashboard**, and match its price expectations.

Sources: [ito.ai](https://www.ito.ai/), [Product Hunt](https://www.producthunt.com/p/ito-ai-code-review-that-runs-code/ito-6), [tech-insider review](https://tech-insider.org/ito-ai-code-review-that-runs-your-code/), [EveryDev](https://www.everydev.ai/developers/ito-ai).
