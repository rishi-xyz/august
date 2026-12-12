# Meticulous

> **TL;DR:** Visual E2E regression testing built from recorded or agent-generated sessions, replayed deterministically on a Chromium-based engine. It has PR comments and strong logos (Notion, Dropbox, Wiz, ElevenLabs), and raised a $15M Series A (Jul 2026). It is frontend-visual focused, with backend and performance testing "planned". **Threat: medium-high** for frontend-heavy teams. Its deterministic replay overlaps our "cached replay" idea.

| Field | Detail |
|---|---|
| **What it does** | A recorder script on dev, staging or preview environments (or agent-generated sessions) records sessions. Meticulous tracks the code branches executed and maintains a visual E2E suite. Tests are added and removed automatically (P, homepage) |
| **Trigger** | Every PR. Posts a PR comment summarizing the impact on workflows. Agents can see the same view before pushing (P) |
| **Builds app or needs URL?** | **Unclear.** The page lists Vercel, Render and Netlify integrations, which suggests it uses preview builds. We found no evidence that it builds a backend. Unknown. |
| **Test types** | Visual E2E (pixel-level diffs). Backend and performance testing announced as roadmap items with the Series A (S). No security. |
| **App types** | Web frontends (React, Next.js, Vue, Angular, Nuxt, SvelteKit, Vite) |
| **Deployment** | SaaS (SOC 2, GDPR). Self-hosting unknown. |
| **Pricing** | Not public |
| **Funding and stage** | $4M seed (YC). **$15M Series A led by Chemistry**, with Menlo Ventures, around July 2026 (S, multiple outlets; dates vary between Jul and Oct). CB Insights lists $19.5M total (S). |
| **Notable customers** | ElevenLabs, Brex, Dropbox, Lovable, Notion, LaunchDarkly, Grafana Labs, Replit, Wealthsimple, Wiz. "100+ organizations" (P) |

## Strengths
- Deterministic scheduling engine. Claims no flakes and thousands of screens in under 120 seconds (vendor claim).
- Zero-authoring: tests come from real usage.
- Excellent enterprise and AI-native logos.

## Limitations
- Visual and frontend focus. It doesn't explore new flows the way an agent would, and doesn't test backend logic yet.
- Needs a recorder snippet in the app, and probably a preview to diff against.
- No security testing. Pricing is opaque.

## User complaints
None found on G2, Reddit or HN in our searches (2026-12-12).

## Relevance to August
Shows that **deterministic replay plus PR-impact summaries** is a winning pattern with top-tier customers. Our version replays *functional* Playwright flows against a full-stack sandbox and adds security. We should study their PR comment format.

Sources: [meticulous.ai](https://www.meticulous.ai/), [Pulse 2.0 Series A](https://pulse2.com/meticulous-raises-15-million-series-a-to-accelerate-ai-powered-software-development/), [citybiz](https://www.citybiz.co/article/916256/meticulous-raises-15m-series-a-led-by-chemistry-to-expand-ai-software-testing/), [Tech Funding News](https://techfundingnews.com/ai-writes-code-faster-than-developers-can-review-it-these-ex-dropbox-and-palantir-brothers-raised-15m-to-fix-that/), [CB Insights](https://www.cbinsights.com/company/meticulous/financials).
