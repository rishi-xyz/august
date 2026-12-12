# Security overlap — Aikido, Snyk Evo, Cycode, Invicti, XBOW, StackHawk, Escape, Veria Labs

> **TL;DR:** 2026 was the year of **"agentic pentesting"**. Every AppSec vendor launched AI agents that exploit running apps, often scoped to the diff, and some generate fixes. They are much better funded than any QA startup (XBOW at more than $1B valuation, Aikido at $4B). **Implication:** August should ship only *baseline* security (SAST, SCA, secrets, and passive or light DAST against our own sandbox) as part of the QA run. Never sell August as a pentest product. Integrate with these tools later.

| Vendor | Product (launch) | What it does | Needs running app? | Pricing (dated) | Funding |
|---|---|---|---|---|---|
| **Aikido** | Infinite; Deploy Sandbox Testing | Per-deploy, diff-scoped AI pentest. Sandbox runtime tests on PRs | Infinite: target URL (source optional). Sandbox: builds PR | **$10 per agent, up to 30 min** (P, 2026-12-12). The seed said $16; not confirmed | $370M Series C at $4B (Dec 2026). See [profile](../profiles/aikido.md) |
| **Snyk** | Evo Continuous Offensive Security: unveiled 2026-05-27, **GA 2026-08-04** at Black Hat. Evo Agentic AppSec on 2026-10-15 (P) | AI pentesting and agent red teaming. Remediation agent | Yes | Not public | Public-company-scale private firm; not researched |
| **Cycode** | Offensive Security module with **Cycode Red** (2026-12-02) (P) | Black-box DAST plus white-box agents that read code, sign in as users and attempt exploits. Proven exploit → PR → retest | Yes | Not public. One free agentic pentest for new Complete customers (P) | Not researched |
| **Invicti** | **Agentic Pentest** (2026-07-29/30) (P) | Multi-agent recon and attack on top of proof-based DAST. Uses source code when available | Yes | Intro offer "≤$500 per advanced assessment" through 2026-12-31 (P) | Not researched |
| **XBOW** | Autonomous pentester | Reached top ranks on HackerOne (2025). On-demand pentests | Yes | Pentest On-Demand from **$6,000** (Nov 2025, S) | **$120M Series C at >$1B** (2026-03-18, P), +$35M extension (2026-05-06) |
| **StackHawk** | Dev-first DAST in CI | Scans running apps in CI/CD (ZAP heritage) | Yes (you run the app in CI) | Wingman about **$10 per user/mo** with 50 agentic scans (S, unverified). Older: $39–59 per contributor/mo (S) | Not researched |
| **Escape** | Business-logic DAST, ASM, AI pentesting ("Cascade") | API and web DAST, chained attacks | Yes | AWS Marketplace units. AI pentest about $3,000 per unit (Aikido-reported, competitor, S) | **$18M Series A** led by Balderton (2026-03-10, P). 2,000+ customers (vendor via Expert Insights, S) |
| **Veria Labs** | Continuous AI pentesting (YC F25) | Agents pentest code continuously | Unknown | Not public | $3.2M seed reported (S). CB Insights: $500K (S) |

## Overlap with August

| Capability | Security vendors | August v1 |
|---|---|---|
| SAST, SCA, secrets | Core product | Bundled OSS scanners, summarized in the PR |
| DAST | Deep, authenticated, proof-based | **Light**: passive plus baseline ZAP, auth-aware, **against our throwaway sandbox only** |
| Exploit proof | Agentic pentest | Out of scope. Optional future "deep pentest" via partner integration |
| Functional QA in a browser | Absent (Aikido Sandbox has no browser yet) | **Core** |

**Insight:** Security tools can test the running app at runtime but don't do functional QA. QA tools don't do security. A single run that does both is still rare (see [feature matrix](../../analysis/feature-matrix.md)). But security budgets sit with a different buyer, so this is a **bonus feature that strengthens the "one run" story**, not the wedge.

Sources: [Aikido Infinite](https://www.aikido.dev/attack/infinite), [Snyk Evo COS](https://snyk.io/news/snyk-launches-evo-continuous-offensive-security), [Help Net Security Snyk](https://www.helpnetsecurity.com/2026/08/04/snyk-evo-continuous-offensive-security-cos/), [Snyk Evo Agentic AppSec](https://snyk.io/news/snyk-launches-evo-agentic-appsec/), [Cycode blog](https://cycode.com/blog/introducing-cycode-offensive-security/), [Help Net Security Cycode](https://www.helpnetsecurity.com/2026/12/03/cycode-offensive-security/), [Invicti launch](https://www.invicti.com/blog/web-security/invicti-agentic-pentest-launch), [Invicti PR Newswire](https://www.prnewswire.com/news-releases/invicti-launches-agentic-pentest-to-transform-modern-penetration-testing-302838534.html), [Invicti offer](https://www.invicti.com/plp/plp-penetration-testing), [XBOW Series C](https://xbow.com/news/xbow-raises-120m-to-scale), [XBOW extension](https://xbow.com/news/xbow-secures-additional-35m-from-strategic-investors), [SecurityWeek XBOW](https://www.securityweek.com/autonomous-offensive-security-firm-xbow-raises-120m-at-1b-valuation/), [StackHawk pricing](https://stackhawk.com/pricing), [Escape Series A](https://escape.tech/blog/escape-raises-18m-series-a/), [Expert Insights Escape](https://expertinsights.com/application-security/escape-in-depth-review-analysis), [Aikido: Escape alternatives (competitor-written)](https://www.aikido.dev/blog/escape-tech-alternatives), [Veria Labs YC](https://ycombinator.com/companies/veria-labs), [StartupHub Veria](https://www.startuphub.ai/news/veria-labs-raises-3-2m).
