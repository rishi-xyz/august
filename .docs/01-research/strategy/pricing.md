# Pricing analysis

> **Owner decision (2026-12-12):** tiers below are accepted as the pricing direction. Free tier cloud runs reduced to **10/month** (self-hosted runner stays unlimited).

> **TL;DR**
> - **Market anchors (Dec 2026):** about **$1 per web test run** (QA Wolf self-serve), **$1.78 per run** (QA.tech Starter), Momentic's per-step pricing (**$0.0125 per step**, about $0.19 for a 15-step test), **$2,500/mo** flat managed (Bug0), and five-figure managed ACV (QA Wolf, unverified about $83K).
> - **Our cost estimate:** a cached PR run costs about **$0.10–0.13**. A typical impact-mode PR with one new flow costs about **$0.85–0.90**. A first full exploration of a 20-flow app costs about **$7.30–7.40** (Sonnet-class model). See the assumptions below.
> - **Proposed tiers:** **Free** (OSS runner with BYO key, plus a small cloud allowance), **Team $299/mo** (annual; 500 cloud runs and 50 AI flow credits; unlimited self-hosted replay), **Enterprise from about $25K/yr**. Target gross margin of 65% or more at full utilization.

## 1. Competitor pricing models

| Model | Who | Numbers (date, source) |
|---|---|---|
| **Per run (credits)** | QA Wolf | Pup $50/mo (yearly) for 250 credits. Pack $150/mo for 1,500. $1 per extra credit. Web run = 1 credit per 5 min. Mobile/desktop = 3. Up to 3 retries free. Unlimited AI and seats (P, 2026-12-12) |
| **Per run (credits)** | QA.tech | Starter $89/mo for 50 runs (about $1.78/run). Creation and maintenance free (P) |
| **Per step + per AI call** | Momentic | $0.0125/step. $0.025/AI step. $0.005/browser-min. $0.10/test-selection. $0.39/classification. $1.25/triage-heal. Free $50 usage. Scale $500/mo (P) |
| **Credits (undefined unit)** | TestSprite | $0 (150 credits) / $19 (400) / $39 (800) / $69 (1,600) / Enterprise $199+ for 10 seats (P) |
| **Per review / subscription** | Ito | 100 reviews free, then $40/mo (Product Hunt, S) |
| **Usage, unpublished** | CodeRabbit Verify | "Billed by usage after trial", no rates (P) |
| **Flat managed** | Bug0 | $2,500/mo, up to 500 flows, unlimited runs (P) |
| **Managed, quote** | QA Wolf CaaS, Checksum (per workflow), Spur (annual by run volume), Ranger | Not public. QA Wolf median ACV about $83K/yr per Vendr (seed finding; page blocked, unverified) |
| **Per pentest agent** | Aikido Infinite | $10 per agent, up to 30 min (P) |
| **Per assessment** | Invicti, XBOW, Escape | Invicti ≤$500 per assessment (promo to 2026-12-31, P). XBOW from $6,000 (Nov 2025, S). Escape about $3,000/unit (competitor-reported, S) |
| **Per seat / user** | KaneAI ($19–199 per user, S), StackHawk (about $10 per user Wingman, S), CodeAnt (about $20–24 per user, S) | — |
| **Per parallel / screenshot** | BrowserStack, Sauce, Percy, Chromatic | Percy free 5K screenshots (P). Chromatic $179/$399 (S) |
| **Shutdown reference** | Octomind (closed) | $89 / $589 per month by test-case count (S) |

**Patterns:** (1) Self-serve AI QA has converged on **usage (runs or credits) with no seat fees**. (2) Developers dislike opaque AI-call metering (Momentic's triage fees were criticized, S). (3) Managed services charge 10–100x more for outcomes.

## 2. Cost per run — estimate

### Assumptions (explicit; all are estimates to validate in a spike)

| # | Assumption | Value |
|---|---|---|
| A1 | LLM prices (Anthropic, P, 2026-12-12) | Sonnet 5.5: $2/MTok input, $10/MTok output, $0.10 cache hit. Haiku 5.5 (≤100K prompt): $0.10 / $0.50 / $0.01. Opus 5.5: $4 / $20 / $0.20 |
| A2 | Tokens per agent step (browser action) | 15K input (a11y snapshot, screenshot, tools, history), **80% cache hits**, 400 output tokens. Cache-write premium ignored |
| A3 | Steps per flow during exploration | 30 (includes retries and assertions) |
| A4 | App size | 20 user flows |
| A5 | Planning and reporting per run | 50K input + 5K output (Opus-class) = **$0.30** at A1 prices |
| A6 | Healing a broken flow | 10 steps + 1 triage call ≈ **$0.13** (Sonnet) |
| A7 | Sandbox size | 4 vCPU, 8 GiB (app + DB + browser) |
| A8 | Compute price per hour (our calc from P pages) | E2B: 4×$0.0504 + 8×$0.0162 = **$0.33/hr**. Modal sandbox: 2 cores×$0.142 + 8×$0.024 = **$0.48/hr** |
| A9 | Durations | Build + boot + seed: 6 min. Existing tests: varies (excluded; customer-dependent). Cached replay of 20 flows: 6 min. Security scans: 4 min. Exploration: about 2 min per flow |
| A10 | Storage and egress for traces and videos | Assumed negligible (<$0.01/run). **Unverified** |
| A11 | Self-hosted runs | Compute paid by the customer. LLM paid by us (our key) or the customer (BYO key) |

### Per-step and per-flow LLM cost

| Model | Per step | Per flow (30 steps) | Full exploration (20 flows) |
|---|---|---|---|
| Haiku 5.5 | $0.0006 | $0.019 | $0.37 |
| **Sonnet 5.5** | **$0.011** | **$0.34** | **$6.72** |
| Opus 5.5 | $0.022 | $0.67 | $13.44 |

Example calculation for Sonnet per step: 3K uncached × $2/M = $0.006, plus 12K cached × $0.10/M = $0.0012, plus 400 out × $10/M = $0.004, for a total of $0.0112.

### Per-run scenarios (cloud, Sonnet for exploration)

| Scenario | Compute | LLM | **Total** |
|---|---|---|---|
| **A. First full exploration** (20 flows; about 50 min) | $0.28–0.40 | $6.72 + $0.30 = $7.02 | **about $7.30–7.40** |
| **B. Typical PR, impact mode** (4 cached flows + 1 new + 1 heal; about 16 min) | $0.09–0.13 | $0.34 + $0.13 + $0.30 = $0.77 | **about $0.86–0.90** |
| **C. Cached regression only** (nothing new or broken; about 16 min; cheap Haiku summary) | $0.09–0.13 | ≈ $0.00–0.01 | **about $0.10–0.13** |
| **D. Self-hosted cached run** | $0 (customer) | ≈ $0–0.01 | **about $0.01** |

**Sensitivities:** Using Opus for exploration doubles the LLM cost. Haiku cuts it about 18x, but likely with lower quality, so test it. The cache-hit ratio (A2) is the biggest lever: at 0% caching, Sonnet costs about $0.034/step. Larger apps scale roughly linearly with flows.

## 3. Proposed tiers

Billing units:
- **Run** = one triggered pipeline (build, existing tests, replay, security) on one commit, up to 30 min. Billed in 30-min blocks above that.
- **AI flow credit** = one flow explored or healed by the AI.

| | **Free** | **Team** | **Enterprise** |
|---|---|---|---|
| Price | $0 | **$299/mo** annual ($349 monthly) | **From about $25K/yr** (annual) |
| Self-hosted runner (OSS) | ✅ unlimited, **BYO LLM key**, local HTML report | ✅ unlimited replay runs, connected to the dashboard | ✅ plus air-gapped and on-prem control plane option |
| Cloud runs / month | **10** | 500 (then $0.25/run) | Volume pricing |
| AI flow credits / month | 10 | 50 (then $1.50/credit) | Volume or BYO model (Bedrock, Vertex) |
| Repos | 1 | 10 | Unlimited |
| Seats | 3 | Unlimited | Unlimited |
| Concurrency | 1 sandbox | 5 sandboxes | Custom |
| Security (SAST/SCA/secrets, light DAST) | ✅ | ✅ | ✅ plus SARIF export and integrations |
| Dashboard retention | 7 days | 90 days | Custom |
| SSO/SAML, SCIM, audit log, SLA | ❌ | ❌ | ✅ |
| Support | Community | Email, 1 business day | Dedicated channel |

### Margin check (Team, fully used)

| Item | Cost |
|---|---|
| 500 cloud runs × $0.12 (scenario C) | $60 |
| 50 AI flow credits × $0.47 (Sonnet flow plus healing mix) | $24 |
| Run summaries/reports, 500 × $0.02 (Haiku/Sonnet mix, assumption) | $10 |
| **Total COGS** | **about $94 → about 69% gross margin on $299** |
| Overage: $0.25 run vs. about $0.12 cost; $1.50 credit vs. $0.34–0.67 cost | 52% / 55–77% margin |

Typical utilization will be below 100%, so effective margin should be higher. Self-hosted replay runs cost us almost nothing, so offering them unlimited is safe.

### Why these numbers
- **$0.25 per cloud run** is 4x cheaper than QA Wolf's $1 per run and about 7x cheaper than QA.tech's $1.78. That's only possible because of cached replay. It's a clear, defensible price story.
- **$1.50 per AI flow credit** makes AI usage visible but bounded, unlike Momentic's many metered call types.
- **$299/mo** sits between cheap dev tools (TestSprite $69, Ito $40) and Momentic Scale ($500). It's justified by the bundled sandbox, security and self-hosting.
- **Enterprise at about $25K/yr** is below Bug0 (about $30K/yr) and the reported QA Wolf managed ACV, with no humans needed.

**To validate:** willingness to pay in design-partner interviews (see [go-to-market](go-to-market.md)), real tokens per step, and real boot times. Re-price after 20 real repos.
