# Market overview — AI-driven QA and testing

> **TL;DR**
> - **Size:** Analyst estimates vary roughly 10x depending on the definition. Narrow "AI-enabled testing" is about **$1.0B in 2025** (Fortune Business Insights, 18.3% CAGR). Broad "AI-powered testing/QA" is about **$8.8–9.3B in 2025** (MarketsandMarkets, Mordor), growing 22–27% a year. Gartner expects **70% of enterprises** to have AI-augmented testing tools in their toolchain by 2028, up from about 20% in early 2025.
> - **Why now:** Agents now start a large share of PRs: more than 40% in Sept 2026, per secondary reports of Octoverse 2026. DORA 2025 says AI raises instability. Developers distrust AI output: 46% don't trust its accuracy (Stack Overflow 2025). Verification is the bottleneck.
> - **Buyers:** The eng lead or VP Eng/CTO owns the budget at startups and scale-ups. QA leads are influencers where they exist. Security buys separately and has its own budget.
> - **Caution:** The space is crowded and losing players. At least 4 AI-testing tools shut down in 2026 (Octomind, Bugster, Tusk, DogQ).

All figures are dated. "(P)" means a primary source and "(S)" a secondary one. See [sources](../sources.md).

## 1. Market size

| Source (year) | Definition | 2025 value | Forecast | CAGR | Notes |
|---|---|---|---|---|---|
| Fortune Business Insights (2026 listing) | AI-enabled testing | $1.01B | $1.21B (2026) → $4.64B (2034) | 18.3% | Narrow; paywalled report, figures from listing pages (S) |
| Research and Markets (2026 listing) | AI-enabled testing | $544M | $1.39B (2031) | 17.05% | Narrow (S) |
| The Business Research Company (listing) | AI-enabled testing | not shown | $2.04B (2030) | 18.4% | (S) |
| Spherical Insights | AI-enabled testing | $1.02B | $5.43B (2035) | 18.2% | (S) |
| MarketsandMarkets | AI test automation | $8.81B | $35.96B (2032) | 22.3% | Broad (S, press release) |
| Mordor Intelligence | AI-powered software testing and QA | $9.32B | $11.99B (2026) → $39.43B (2031) | 26.88% | Broad (S) |
| Gartner MQ for AI-Augmented Software Testing Tools (Oct 2025) | Adoption, not dollars | — | 70% of enterprises by 2028, up from about 20% in early 2025 | — | First MQ for this category. Leaders include Tricentis, OpenText and Keysight (vendor releases) (S) |

**How to read this:** The narrow numbers (about $1B) are closer to the tooling budget that AI-native QA startups compete for. The broad numbers include services and the legacy automation being re-labeled "AI". For a bottom-up sanity check, see [pricing analysis](../strategy/pricing.md). A 30-engineer team paying $3.6K–$25K a year implies a very large addressable base among the millions of active GitHub orgs. That is an inference, not a sourced number.

## 2. Why now

| Signal | Data | Date | Source |
|---|---|---|---|
| Agents write the PRs | More than 40% of GitHub PRs in Sept 2026 started from an AI-agent draft, up from 17% in March. Agents started about 110M PRs in Sept. | Oct 2026 | Octoverse 2026 via Visual Studio Magazine (S). Primary report not read. |
| PR volume rising | 43.2M merged PRs per month on average, up 23% YoY | Oct 2025 | GitHub Octoverse 2025 (P) |
| AI raises instability | 90% of respondents use AI at work. AI improves throughput but still increases delivery instability. | Sept 2025 | DORA 2025 report (P); InfoQ coverage (S) |
| Low trust in AI output | 46% don't trust AI output accuracy (up from 31%). 66% cite "almost right" answers as their top frustration. | Jul 2025 | Stack Overflow Developer Survey 2025 (P) |
| Tooling ready | Playwright v1.56 (Oct 2025) shipped Planner, Generator and Healer agents. Playwright MCP exists. Cheap capable models are available (e.g. Claude Haiku 5.5 at $0.10 per MTok input). | 2025–2026 | Playwright docs (P); Anthropic pricing (P) |
| Code review moved to runtime | CodeRabbit launched **Verify**, which runs PR apps in a sandbox (public beta 2026-11-18). Builder.io launched a Quality Review Agent (2026-04-30). | 2026 | Vendor docs (P) |

**Takeaway:** Code generation has scaled faster than verification. Reading the diff (AI code review) is commoditizing. The next layer is *running* it. Large well-funded players (CodeRabbit, Aikido, QA Wolf) are converging on that layer right now.

## 3. Buyer personas

| Persona | Pain | What they buy on | Budget? |
|---|---|---|---|
| **Eng lead / EM** (5–30 engineers) | PRs pile up, regressions reach prod, and nobody owns E2E tests | Fewer escaped bugs, PR-time signal, low setup effort | Often has a tools budget up to a few $K/mo; above that needs VP sign-off |
| **VP Eng / CTO** (seed–Series C) | Shipping velocity vs. quality; AI-written code risk; no QA team | Replacing or avoiding QA hires, and a merge gate they can trust | **Primary budget owner** at startups |
| **QA lead / SDET** (where present) | Test maintenance, flaky suites, coverage gaps | Self-healing, deterministic replay, owned Playwright code, dashboards | Influencer; owns budget in larger orgs |
| **Security / AppSec lead** | Pentests are yearly; SAST is noisy | Proven exploitability, low noise, compliance evidence | **Separate budget**, usually already spent on Snyk, Aikido and similar |
| **Platform / DevEx engineer** | Preview environments are expensive and flaky; CI minutes | Self-hosted runner, no new infrastructure, fits CI | Influencer; often the hands-on evaluator |

**Budget owner for August v1:** the VP Eng or CTO at startups and scale-ups. Security buyers are a later upsell, not the entry point. See [positioning](../strategy/positioning.md).

## 4. How teams test today

| Practice | Evidence | Implication for us |
|---|---|---|
| Unit tests in CI plus occasional E2E | Playwright is the most-adopted JS E2E framework; State of JS 2025 reports high satisfaction (secondary reports of about 91% vs 72% for Cypress; unverified) | Run the existing Playwright, Cypress, Jest, Vitest and pytest suites first. Generate Playwright output. |
| Preview deployments per PR (Vercel, Netlify, Render) | AI QA tools like CodeAnt and QA.tech *require* a public HTTPS preview URL (P) | Frontend-only previews often lack a real backend or DB. That gap is our wedge (hypothesis a). |
| Ephemeral full-stack environments (Bunnyshell, Uffizzi, Qovery) | Bunnyshell charges $0.007 per environment-minute (P). Uffizzi's open-source repo has had no pushes since Aug 2024 (P). | Full-stack previews cost time and money. Many teams don't have them. |
| Managed QA services | QA Wolf (Vendr median ACV about $83K/yr per seed finding; Vendr page returned 403, unverified), Bug0 ($2,500/mo), Checksum, Spur, Ranger | A large share of spend goes to humans plus AI. A product that needs no humans can undercut them. |
| Manual QA and "click around before release" | Common at seed stage (anecdotal; no hard data found) | Our free tier competes with doing nothing. |
| Security: SAST/SCA in CI plus annual pentest | Aikido, Snyk and Cycode now sell continuous AI pentesting (2026) | Light security in the same run is a bonus, not the pitch. |

## 5. Market dynamics to watch

- **Consolidation and shutdowns (2026):** Octomind (letter 2026-04-23), Bugster (2026-05-22), Tusk (2026-06-10) and DogQ (2026-09-01) shut down. TesterArmy's hosted product is winding down (ends 2027-01-15). Tricentis acquired Tabnine (2026-07-30). Source: aiqadirectory status page (S), vendor pages (P).
- **Big rounds in adjacent spaces:** Aikido raised $370M at a $4B valuation (Dec 2026). XBOW raised $120M Series C at more than $1B (Mar 2026). CodeRabbit raised a $60M Series B (Sep 2025). The money is in security and code review, not in pure QA.
- **Open source is commoditizing test generation:** Playwright agents (Apache-2.0), `e2e` (Apache-2.0, $8M seed, about 15K stars), Stagehand (MIT) and Browser Use (MIT). The value moves to *infrastructure* (building and booting apps) and *trust* (evidence, low noise, self-hosting).

See [competitors](../competitors/README.md) and the [feature matrix](../analysis/feature-matrix.md).

**Key sources:**
- [Mordor Intelligence](https://www.mordorintelligence.com/industry-reports/ai-powered-software-testing-and-qa-market)
- [MarketsandMarkets](https://www.marketsandmarkets.com/PressReleases/ai-test-automation.asp)
- [Fortune Business Insights listing](https://www.marketresearch.com/Fortune-Business-Insights-Pvt-Ltd-v4286/AI-enabled-Testing-Size-Share-44463249/)
- [Research and Markets](https://www.researchandmarkets.com/reports/6227058/ai-enabled-testing-market-report)
- [Gartner MQ abstract](https://www.gartner.com/en/documents/7017598) and the [Keysight summary of the 70% figure](https://www.keysight.com/blogs/en/tech/software-testing/keysight-leader-gartner-ai-augmented-sw-testing-tools)
- [DORA 2025](https://services.google.com/fh/files/misc/2025_state_of_ai_assisted_software_development.pdf)
- [Octoverse 2025](https://github.blog/news-insights/octoverse/octoverse-a-new-developer-joins-github-every-second-as-ai-leads-typescript-to-1/) and [Octoverse 2026 coverage](https://visualstudiomagazine.com/articles/2026/10/29/github-octoverse-agents-started-more-than-40-percent-of-september-pull-requests.aspx)
- [Stack Overflow 2025](https://stackoverflow.blog/2025/07/29/developers-remain-willing-but-reluctant-to-use-ai-the-2025-developer-survey-results-are-here)
- [Anthropic pricing](https://platform.claude.com/docs/en/about-claude/pricing)

Full list in [sources](../sources.md).
