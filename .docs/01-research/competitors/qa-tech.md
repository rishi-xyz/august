# QA.tech

> **TL;DR:** A Stockholm-based agentic QA product. A GitHub App reviews PRs, generates tests for new functionality, runs them against **preview deployments**, and posts results. It also does exploratory testing on PRs. Starter is $89/mo for 50 run credits. **Threat: medium-high.** It's the closest "AI QA on every PR" product, but it needs previews, is cloud-only and has no security testing. It also writes comparison content that is critical of sandbox approaches like CodeRabbit Verify, which is biased.

| Field | Detail |
|---|---|
| **What it does** | AI agents create, run and maintain E2E tests. PR review generates tests for the change, plus exploratory testing on PRs. You can chat with the bot in PR comments (P, product page and changelog) |
| **Trigger** | Every PR with a preview deployment (GitHub, GitLab). Can also run post-merge against staging or prod when there's no preview (P, and its own blog) |
| **Builds app or needs URL?** | **Needs a preview or staging URL.** Enterprise offers private network access through SSH tunnels (P) |
| **Test types** | Functional E2E and exploratory, plus visual PR testing (Product Hunt launch). No SAST or DAST. a11y and performance unknown. |
| **App types** | Web |
| **Deployment** | SaaS. Enterprise supports BYO model key and SSH tunnels. No self-hosting mentioned. |
| **Pricing** | **Free trial** (10 credits, 1 app). **Starter $89/mo** (50 credits/mo, up to 5 users, 2 apps). **Growth** custom (up to 50 users). **Enterprise** custom. Only executions use credits; creation and maintenance are free (P, qa.tech/pricing.md, 2026-12-12). That works out to about **$1.78 per run** on Starter. |
| **Funding and stage** | "Backed by $5M" per a directory listing (S, unverified). No primary announcement found. |
| **Notable customers** | Lovable (logo, P) |

## Strengths
- PR-native: auto-detects PRs and previews, and has conversational PR comments.
- Exploratory testing on PRs, not just scripted.
- Free creation and maintenance; you pay only for executions.

## Limitations
- Preview URL required for per-PR testing.
- Small run allowance on Starter. Per-run cost is higher than QA Wolf's.
- No security testing and no self-hosting.

## User complaints
G2 page exists, but no substantive complaints surfaced in our searches (2026-12-12).

## Relevance to August
QA.tech is the reference for "PR agent plus preview". Our wedge against it is "no preview needed, plus your runner". Note: QA.tech's blog post "Best Pull Request Testing Tools in 2026" is competitor-written and biased.

Sources: [qa.tech/pricing.md](https://qa.tech/pricing.md), [PR testing](https://qa.tech/product/pr-testing), [Exploratory testing on PRs changelog](https://qa.tech/changelog/exploratory-testing-pull-requests), [Preview deployment testing changelog](https://qa.tech/changelog/preview-deployment-testing), [positioniseverything listing](https://www.positioniseverything.net/tools/qa-tech/), [QA.tech blog: best PR testing tools (competitor-written)](https://qa.tech/blog/best-pull-request-testing-tools).
