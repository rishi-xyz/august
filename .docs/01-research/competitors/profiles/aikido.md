# Aikido Security (Infinite and Deploy Sandbox Testing)

> **TL;DR:** A developer-first AppSec platform (SAST, SCA, secrets, DAST and more) with a **$4B valuation** ($370M Series C, Dec 2026). Two products overlap with us. **Aikido Infinite** runs autonomous pentests on each deployment, scoped to the diff, at **$10 per agent** (up to 30 minutes each). The seed finding said $16; the vendor page says $10. **Aikido Deploy → Sandbox Testing** checks out the PR branch, **builds and starts the app in an Aikido-hosted sandbox**, runs agent-planned tests, and **pushes fixes to the PR branch**. It doesn't use a browser yet. **Threat: high on hypothesis (b)** (unified QA plus security). Aikido can add a browser far faster than we can build an AppSec suite.

| Field | Detail |
|---|---|
| **What it does** | Full AppSec suite. Infinite: AI agents discover, exploit and validate issues in changed code paths, then generate patches and retest. Sandbox Testing: runtime tests of PR changes in a hosted sandbox (P, help docs) |
| **Trigger** | Infinite: when new code lands or on every push to staging; skips irrelevant diffs (P). Sandbox Testing: trigger label on the PR (P) |
| **Builds app or needs URL?** | Sandbox Testing **builds from the PR branch** using your instructions (P). Infinite: "connect your target, define scope"; source access optional (P) |
| **Test types** | SAST, SCA, secrets, DAST, AI pentest. Sandbox runtime tests (no browser or screenshots yet) |
| **App types** | Web apps and APIs (pentest). Code (scanning) |
| **Deployment** | SaaS |
| **Pricing** | Infinite: "$10 USD per agent, agents can run for up to 30 min". Credits at $1 each (P, 2026-12-12). Platform plans on aikido.dev/pricing (not detailed here) |
| **Funding and stage** | $60M Series B at $1B (Jan 2026). **$370M Series C at $4B led by PSG** (Dec 2026). About $455M total. 400+ employees. Revenue reportedly near $100M (FT via Beinsure, S) |
| **Notable customers** | Claims "200k+ teams" (P; the page's figures are inconsistent) |

## Strengths
- Huge distribution and capital. Security buyers already trust it.
- Diff-scoped, per-deploy pentest pricing is transparent and cheap.
- Already builds PR apps in a sandbox.

## Limitations
- Sandbox Testing has no browser or visual evidence yet.
- It **pushes fixes to PR branches**, which some teams won't accept.
- Security-first: functional QA isn't its core.

## Relevance to August
Don't fight Aikido on security depth. Our security layer should be "good-enough baseline in the same QA run" (OSS scanners plus a light ZAP baseline against our sandbox). Position as **complementary**: we could even ingest Aikido or Snyk findings later. Aikido's $10 per pentest agent is a useful price anchor for an optional deep security add-on.

Sources: [Aikido Infinite](https://www.aikido.dev/attack/infinite), [Aikido continuous pentesting docs](https://help.aikido.dev/pentests/continuous-pentesting.md), [Aikido pentest pricing](https://help.aikido.dev/pentests/pentest-pricing.md), [Aikido Deploy Sandbox Testing](https://help.aikido.dev/aikido-deploy/sandbox-testing.md), [SiliconANGLE Series B](https://siliconangle.com/2026/01/14/aikido-security-raises-60m-series-b-1b-valuation-unify-application-security/), [Futurum Series C](https://futurumgroup.com/insights/aikido-raises-370m-to-build-a-platform-from-the-developer-up/), [BankInfoSecurity Series C](https://www.bankinfosecurity.com/aikido-raises-370m-for-workforce-security-data-sovereignty-a-33633), [Beinsure](https://beinsure.com/news/aikido-security-raises-370mn-in-series-c/).
