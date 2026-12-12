# Stably AI

> **TL;DR:** A YC startup that turns plain-English test descriptions into Playwright code, runs it in the cloud or your CI, and proposes fixes when tests break. It has a CLI workflow (Plan, Create, Run, Fix + Review), and its open-source Orca IDE is MIT-licensed. It also had a Vercel AI accelerator win. **Threat: medium.** It's a "Playwright authoring plus healing" product and doesn't build apps or do security.

| Field | Detail |
|---|---|
| **What it does** | No-code editor, recorder or NL steps that sync to Playwright code in Git. AI proposes updates when tests break (P, stably.ai) |
| **Trigger** | "In cloud or your CI". The page doesn't describe PR or preview triggers (P). The seed finding says it tests the PR preview URL; unverified on its site. |
| **Builds app or needs URL?** | **Needs a running app/URL.** No evidence of building. |
| **Test types** | UI E2E. Others unknown. |
| **App types** | Web |
| **Deployment** | SaaS plus your CI. Orca IDE is open source (MIT) |
| **Pricing** | Not on the homepage. Third parties report a free tier with $10/mo credits (EveryDev, S) and $39/mo (unverified, S) |
| **Funding and stage** | YC W22 per the YC listing. Funding conflicts: $500K (Caplight) vs $7.7M (EveryDev) (S). Vercel Ventures invested through its AI accelerator (P, Vercel blog) |
| **Notable customers** | Tesla, ClickHouse, Samsara, Curebase (logos, P) |

## Strengths
- Output is real Playwright code in Git, so there's no lock-in.
- Strong logos for its size. Multiple authoring modes.

## Limitations
- No sandbox build, no security, and no public pricing.
- PR-trigger story unclear from public pages.

## User complaints
None found.

## Relevance to August
Confirms "Playwright code as the artifact" as table stakes. Little overlap with our wedge.

Sources: [stably.ai](https://www.stably.ai/), [YC launch](https://www.ycombinator.com/launches/NvN-stably-tests-every-code-change-like-your-best-engineer-would), [YC company page](https://ycombinator.com/companies/stably), [Vercel case study](https://vercel.com/blog/how-stably-ships-ai-testing-agents-in-hours-not-weeks), [Caplight](https://www.caplight.com/company/onorca), [EveryDev](https://www.everydev.ai/developers/stablyai).
