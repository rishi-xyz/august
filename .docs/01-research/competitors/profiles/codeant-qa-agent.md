# CodeAnt AI — QA Agent

> **TL;DR:** A YC-backed AI code review and code security vendor that added a browser QA Agent. The agent opens each PR's **preview deployment**, signs in as a test user, tests the changed behavior, and reports only failures tied to the change. It's limited to selected GitHub customers. **Threat: medium.** It bundles code review, security and QA, similar to our "unified" idea, but it needs a public preview URL.

| Field | Detail |
|---|---|
| **What it does** | Part of the CodeAnt PR review product. Opens the preview in a real browser and reports failures tied to the PR, with screenshots and a recording (P, docs) |
| **Trigger** | A GitHub deployment status of `success` with `environment_url` or `target_url`, or a URL from the deployment or commit status APIs. Manual "Run QA now" (P) |
| **Builds app or needs URL?** | **Needs a preview** that is "publicly reachable over HTTPS from CodeAnt AI" (P) |
| **Test types** | PR-scoped functional checks. CodeAnt separately sells SAST/code security and AI code review. DAST unknown. |
| **App types** | Web |
| **Deployment** | SaaS. Self-hosted unknown for the QA Agent. |
| **Pricing** | Not public for the QA Agent. Code review and security are about $20–24 per user/mo (S, StackPick 2026; vendor blog Feb 2026). 2025 launch coverage said $10–40 per developer/mo. |
| **Funding and stage** | $2M seed (May 2025; YC, VitalStage, Uncorrelated) (S) |
| **Notable customers** | Not found for the QA Agent |

## Strengths
- Bundled with code review and SAST, so it's one vendor and one PR comment.
- Clear guidance on auth: disposable least-privilege QA accounts and short-lived credentials for untrusted PRs.

## Limitations
- Requires a public HTTPS preview, which doesn't work for private networks or teams without previews.
- Limited availability: "selected GitHub customers", enabled by contacting support.
- No documented merge-blocking check or PR-comment trigger (S).

## User complaints
None found.

## Relevance to August
Validates the **QA plus security bundle** idea from the code-review side. CodeAnt's preview dependency is exactly the gap that hypothesis (a) targets. Its auth guidance is worth copying in our docs.

Sources: [CodeAnt QA Agent docs](https://docs.codeant.ai/pull_request/features/frontend_qa), [CodeAnt QA Agent blog](https://codeant.ai/blogs/codeant-ai-qa-agent), [QA Agent page](https://codeant.ai/ai-code-review/qa-agent), [SecurityWeek seed](https://www.securityweek.com/codeant-ai-raises-2-million-for-code-quality-and-application-security-platform/), [StackPick pricing](https://stackpick.net/pricing/codeant-ai/).
