# Autonoma

> **TL;DR:** A source-available (**BSL 1.1**, converts to Apache-2.0 in March 2028) E2E platform. AI agents navigate web and mobile apps and catch regressions on every PR, with no test code. It runs as a GitHub App that reads the repo to plan tests, and can be **self-hosted for free with no feature limits** (vendor claim). Cloud is about $499/mo (third-party listings). **Threat: medium-high on hypothesis (f).** It already offers a self-hostable AI E2E platform. Traction looks small (about 260 GitHub stars).

| Field | Detail |
|---|---|
| **What it does** | AI agents explore the app end to end and report regressions on PRs. Plans tests from repository code (P, homepage and blog) |
| **Trigger** | GitHub App on PRs (P). Vercel Marketplace integration (P) |
| **Builds app or needs URL?** | **Unknown.** It reads the repo, but we found no evidence that it builds and boots the app. The Vercel integration suggests it uses previews. |
| **Test types** | Functional E2E. No security. |
| **App types** | Web, iOS, Android (S, directory listings) |
| **Deployment** | Cloud, or **self-host** on Kubernetes, Docker or Node (P, blog). Repo `Autonoma-AI/autonoma` has about 261 stars, last push 2026-09-04 (GitHub API, 2026-12-12) |
| **Pricing** | Free (100K credits per listing), self-hosted $0, **Cloud $499/mo**, Enterprise custom (S, directories; not confirmed on vendor site) |
| **Funding and stage** | CB Insights: $50K over 2 rounds (Seed 2024-04-17) (S). Another source mentions a second round in Jan 2025 (S). Early stage. |
| **Notable customers** | Not found. AWS Startups case study exists (P, AWS) |

## Strengths
- Self-host everything for free, which directly addresses code-privacy buyers.
- Repo-aware planning. Web and mobile.

## Limitations
- BSL isn't OSI open source.
- Low community traction, and the last push was 3 months ago, so activity is slowing.
- No security testing. Build-from-repo is unclear.

## User complaints
None found. Autonoma publishes many "open source alternative to X" pages, which are competitor-written and biased.

## Relevance to August
Proves that a self-hostable AI E2E product exists, so **self-hosting alone isn't a moat**. Our edge has to be self-hosted **plus** building a full-stack sandbox **plus** security. Low traction suggests self-hosting by itself didn't drive adoption.

Sources: [getautonoma.com](https://www.getautonoma.com/), [Autonoma open-source announcement](https://getautonoma.com/blog/introducing-open-source-ai-self-driving-testing), [Self-hosted E2E blog](https://getautonoma.com/blog/self-hosted-e2e-testing-platform), [GitHub Autonoma-AI/autonoma](https://github.com/autonoma-ai/autonoma), [Vercel marketplace](https://vercel.com/marketplace/autonoma-ai/ui-testing), [CB Insights](https://www.cbinsights.com/company/autonoma/financials), [EveryDev](https://www.everydev.ai/developers/autonoma-ai).
