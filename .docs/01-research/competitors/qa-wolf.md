# QA Wolf

> **TL;DR:** A market leader in "AI plus managed QA". It sells Playwright and Appium tests, PR testing against preview environments, AI test selection and an MCP endpoint. It cut entry pricing to self-serve credit plans in late Nov 2026 ($50/mo for 250 credits), while still selling high-ACV managed "Coverage-as-a-Service". **Threat: high** as the default choice for budget-holding VPs. It needs previews and is cloud-only.

| Field | Detail |
|---|---|
| **What it does** | Platform plus optional managed service. An AI agent writes and maintains Playwright (web) and Appium (mobile) tests. Humans investigate failures in the managed tier. "80%+ automated coverage" guarantee in Coverage-as-a-Service (P, pricing page) |
| **Trigger** | Per-PR runs in "an isolated preview environment". Reported as a required GitHub status check. Starts when a PR enters the merge queue (P, docs). AI picks the relevant tests per PR (P, homepage). Scheduled runs too. |
| **Builds app or needs URL?** | **Needs preview environments** (P, docs) |
| **Test types** | Functional E2E (web, mobile, desktop). Performance analytics on Enterprise. No SAST or DAST. Visual and a11y unknown. |
| **App types** | Web (Chrome, Firefox, WebKit, Electron on Linux), iOS (real devices), Android, desktop (Windows and macOS) (P) |
| **Deployment** | SaaS. Self-hosting not mentioned. Tests are Playwright code, so they're portable (TechCrunch 2024, S). |
| **Pricing** | Credits since about 2026-11-30 (PricingSaaS, S). **Pup $50/mo** yearly ($65 monthly per FAQ) with 250 credits, web only. **Pack $150/mo** yearly ($200 monthly) with 1,500 credits, web, mobile and desktop, 10 parallel. **Enterprise** custom. Extra credits $1. Web run = 1 credit per 5-minute block. Mobile and desktop = 3 credits (raised from 2 on about 2026-12-07). Up to 3 attempts per run free. Unlimited seats. "Unlimited AI" (P, qawolf.com/pricing, 2026-12-12). Before that: $1 per web run and $2 per mobile run (PricingSaaS, S). Managed services are quote-based. |
| **Funding and stage** | $36M Series B led by Scale Venture Partners, 2024-07-23. About $56M total reported (TechCrunch, GeekWire, S) |
| **Notable customers** | Salesloft, Drata, AutoTrader.ca (2024; 130+ customers then) (S) |

## Strengths
- Strong brand, many reviews (G2 4.8/5 from about 200 reviews), and a guaranteed-coverage managed option that a CTO can just buy.
- Recent self-serve pricing ($1 per run) lowers the entry barrier and anchors **market price at about $1 per web test run**.
- Benchmarks its agent publicly (vendor claims 93% vs 78% for Claude Code on 1,567 evals; unverified).
- Covers web, mobile and desktop.

## Limitations
- Needs preview environments.
- Cloud-only.
- No security testing.
- Managed tier is expensive. The seed finding cites a Vendr median ACV of about $83K/yr, but the Vendr page returned 403 so we could not verify it. G2 shows a "$$$$$" price rating.
- Pricing changed several times in 2026, which may confuse buyers.

## User complaints (G2, Capterra)
- Mostly positive. Critical comments: communication friction with the QA Wolf team, and that it's "hard to tell which parts of the application are being actively tested" without asking support (G2, S).
- Time to implement listed as 2 months (G2).

## Relevance to August
QA Wolf defines the price anchors: **$1 per web run self-serve** and **five-figure managed ACV**. Our cached replay must undercut $1 per run while offering what QA Wolf doesn't: sandbox build, self-hosting and security.

Sources: [qawolf.com/pricing](https://www.qawolf.com/pricing), [QA Wolf PR testing docs](https://docs.qawolf.com/qawolf/PR-testing-for-GitHub-Integrations-2db5b2a994fb80a0aa94f3297d1f60c3), [qawolf.com](https://qawolf.com/), [PricingSaaS 2026W49](https://pricingsaas.com/companies/qawolf/diffs/2026W49), [PricingSaaS 2026W50](https://pricingsaas.com/companies/qawolf/diffs/2026W50), [TechCrunch 2024-07-23](https://techcrunch.com/2024/07/23/qa-wolf-secures-36m-to-grow-its-app-qa-testing-suite), [G2 reviews](https://g2.com/products/qa-wolf/reviews), [Vendr (blocked)](https://www.vendr.com/marketplace/qa-wolf).
