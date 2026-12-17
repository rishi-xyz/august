# Landing site (`apps/web/src/app/(marketing)`)

> **TL;DR:** a fast, static, developer-focused site. The copy comes from [positioning](../01-research/strategy/positioning.md#6-landing-page-messaging), and the pricing from [pricing](../01-research/strategy/pricing.md). One primary call to action: **Start free with GitHub**.

## Pages
| Route | Content |
|---|---|
| `/` | **Built (5.1).** Hero with a sample PR report → how it works (5 steps) and the suggest-only promise → 4 value blocks → self-hosted section → pricing teaser → FAQ → closing CTA |
| `/pricing` | Free (OSS runner + 10 cloud runs) / Team $299 / Enterprise; FAQ on runs and AI credits |
| `/security` | Sandbox isolation, read-only App, suggest-only AI, self-hosted mode, data retention (from the [threat model](../05-security/threat-model.md)) |
| `/open-source` | The runner, Action and agent repos, with a quick start |
| `/login`, `/signup` | Belong to the auth flow; see [auth-and-rbac](auth-and-rbac.md) |

## Hero (option 3 from the research, chosen for the MVP; A/B test later)
> **QA for every commit. No staging required. Code never leaves.**
> August builds each commit in a throwaway sandbox, with its own database and test users. It explores the affected flows in a real browser, runs your tests and security scans, and posts the evidence to your PR. Run it in our cloud or on your own CI runner.

## How `/` is built (checklist 5.1)
- **Files:** `src/app/(marketing)/layout.tsx` (header, `main`, footer for every public page), `page.tsx` (composes the sections), sections in `src/components/marketing/`, button styles in `src/components/ui/button-link.tsx` and the focus ring in `src/components/ui/styles.ts`. All server components; no client JavaScript of our own.
- **Copy and data** live only in `src/content/marketing.ts`: hero, steps, value blocks, the safety promise, the self-hosted workflow and guarantees, pricing tiers, FAQ, section ids and titles. Pricing numbers restate [pricing](../01-research/strategy/pricing.md); change both together.
- **Hero visual:** the "sample PR comment" is an HTML mock of the check and comment August posts (phases, a failing flow, evidence, a suggested diff marked "Nothing was pushed"), labelled "Example report on a pull request". It replaces a screenshot: crisp in both themes, no image weight. The headline's three claims are set as passing checks. Its rows arrive in the page's one load animation (`animate-check-in` in `globals.css`), off under reduced motion. The flow-viewer screenshot waits for the real viewer (5.5).
- **Links:** the CTAs go to `/signup` and `/login` (auth flow, 5.2). `/pricing`, `/security` and `/open-source` are not built yet, so the nav and "Run it on your own runner" point at in-page anchors (`#self-hosted`, `#pricing`, …).
- **Accessibility:** skip link to `main`, one `h1`, every section labelled by its `h2`, the FAQ as native `<details>` (works without JavaScript), status icons paired with screen-reader text, visible focus rings.
- **Test:** `src/app/(marketing)/page.test.tsx` (Vitest, server render) checks the hero, CTAs, every section anchor and heading, pricing, FAQ and the skip link.

## Requirements
- Statically rendered (SSG). Lighthouse ≥ 95 on all four categories. No layout shift.
- Works without JavaScript except the interactive demos.
- Plausible-style privacy-friendly analytics (no cookie banner needed). Events: `cta_click`, `signup_start`. **Not added yet:** the provider (hosted or self-hosted) is an owner decision; the page ships with no third-party scripts.
- Copy lives in one content module (`src/content/marketing.ts`) so it isn't duplicated across pages ([R2](../rules/workflow/dry.md)).
