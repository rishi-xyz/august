# Landing site (`apps/web/src/app/(marketing)`)

> **TL;DR:** a fast, static, developer-focused site. The copy comes from [positioning](../01-research/strategy/positioning.md#6-landing-page-messaging), and the pricing from [pricing](../01-research/strategy/pricing.md). One primary call to action: **Start free with GitHub**.

## Pages
| Route | Content |
|---|---|
| `/` | Hero → how it works (5 steps) → 4 value blocks → sample PR comment + flow-viewer screenshot → self-hosted section → pricing teaser → FAQ → CTA |
| `/pricing` | Free (OSS runner + 10 cloud runs) / Team $299 / Enterprise; FAQ on runs and AI credits |
| `/security` | Sandbox isolation, read-only App, suggest-only AI, self-hosted mode, data retention (from the [threat model](../05-security/threat-model.md)) |
| `/open-source` | The runner, Action and agent repos, with a quick start |
| `/login`, `/signup` | Belong to the auth flow; see [auth-and-rbac](auth-and-rbac.md) |

## Hero (option 3 from the research, chosen for the MVP; A/B test later)
> **QA for every commit. No staging required. Code never leaves.**
> August builds each commit in a throwaway sandbox, with its own database and test users. It explores the affected flows in a real browser, runs your tests and security scans, and posts the evidence to your PR. Run it in our cloud or on your own CI runner.

## Requirements
- Statically rendered (SSG). Lighthouse ≥ 95 on all four categories. No layout shift.
- Works without JavaScript except the interactive demos.
- Plausible-style privacy-friendly analytics (no cookie banner needed). Events: `cta_click`, `signup_start`.
- Copy lives in one content module (`src/content/marketing.ts`) so it isn't duplicated across pages ([R2](../rules/workflow/dry.md)).
