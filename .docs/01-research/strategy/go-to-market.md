# Go-to-market

> **TL;DR:** Validate first, then launch. (1) Run 4 cheap validation experiments in about 6 weeks: a boot-rate study, a concierge PR review, a fake-door landing page, and pricing interviews. (2) Sign 10–15 design partners from the ICP, aiming for 5 paid pilots. (3) Launch an **open-source runner (GitHub Action)** on GitHub Marketplace with a Show HN, then a Product Hunt launch. (4) Grow through coding-agent integrations (MCP) and honest technical content. Avoid Octomind's trap of attention without demand.

## 1. Early channels

| Channel | Play | Why it fits | Metric |
|---|---|---|---|
| **Open-source runner** (Apache-2.0) | `august-run` GitHub Action and CLI: boot the repo in CI, run existing tests and cached Playwright flows, and write an HTML report. Connect it to the cloud dashboard for history, impact mode and AI exploration | Trust (code never leaves), distribution, and a natural answer to e2e and Playwright agents. e2e got about 12K stars in about 2 months (InfoQ, S) | Weekly active repos running the Action |
| **GitHub Marketplace** | List both the GitHub App (cloud) and the Action (self-hosted) | Install where PRs live. Low friction | Installs → first green run |
| **Coding-agent integrations** | MCP server so Claude Code, Cursor or Codex can call "verify this branch". TestSprite, CodeRabbit, Ranger and QA Wolf all ship MCP (P) | AI agents create the PRs, so meet them there | MCP-triggered runs |
| **Show HN** | Launch the OSS runner with a technical post: "We booted 100 open-source web apps from scratch; here's what broke" | HN rewards real data. Use the boot-rate study (experiment 1) | Stars, signups, design-partner leads |
| **Product Hunt** | Launch the cloud product about 4–6 weeks after Show HN | Second wave. Broader dev audience | Signups → activated repos |
| **Dev communities** | Playwright community, r/QualityAssurance and r/ExperiencedDevs (no spam; answer questions), dev.to and Hashnode, Discords of popular frameworks (Next.js, Rails, Django) | Where evaluators are | Referral signups |
| **Content** | "Testing AI-written PRs" playbooks, honest comparisons (flag our own bias), boot recipes per framework | SEO for "AI QA", "PR testing", "no preview environment" | Organic signups |
| **Founder-led sales** | Direct outreach to VP Eng and CTOs at Series A–C SaaS companies with SOC 2 badges and active AI-agent usage (visible in GitHub activity and job posts) | The ICP buys on trust | Meetings → pilots |

## 2. Design-partner strategy

| Item | Plan |
|---|---|
| Target | **10–15 design partners** matching the [ICP](positioning.md#2-ideal-customer-profile-icp). At least 5 privacy-sensitive (fintech, health, B2B selling to enterprise). At least 3 without full-stack previews |
| Offer | Free for 3 months, then 50% off Team or Enterprise for year 1. Direct Slack channel. Roadmap input |
| Ask | Weekly 30-min feedback, permission to measure precision and boot rate, a case study or logo if successful, and an **LOI or paid pilot conversion decision at week 8** |
| Success criteria | ≥80% of partner repos boot with ≤1 config edit. ≥90% of reported bugs accepted as real. ≥1 real bug caught per partner per month that existing CI missed. ≥5 of 15 convert to paid |
| Kill or pivot triggers | <30% boot rate after 6 weeks of iteration, or <2 paid conversions from 15 partners. Then pivot: narrow to one stack, or switch to a self-hosted OSS runner plus services |

## 3. Launch sequence

| Week | Milestone |
|---|---|
| 0–6 | Validation experiments (below) and design-partner recruiting |
| 6–14 | MVP slice: GitHub Action runner, boot, existing tests, exploration, cached replay, PR comment and check |
| 14 | Private beta with design partners |
| 18 | Show HN: OSS runner plus the boot-rate study |
| 20 | GitHub Marketplace listing (App + Action) |
| 22–24 | Product Hunt: cloud product, security scanning, dashboard |

## 4. Validation experiments (before building too much)

| # | Experiment | How | Cost | Pass signal |
|---|---|---|---|---|
| 1 | **Boot-rate study** | Take about 100 public open-source web apps (mixed stacks). Try to auto-boot each in a sandbox with a script plus an LLM helper. Record failure reasons | About 2 engineer-weeks plus a little compute | ≥50% boot automatically in v0. The failure taxonomy tells us what to build. Doubles as Show HN content |
| 2 | **Concierge "PR review"** | For 10 ICP teams, manually (with scripts) build their repo and run an exploratory pass on 3–5 recent PRs. Send a findings report | About 3 weeks | ≥3 teams say "this found something real", and ≥2 ask to keep it |
| 3 | **Fake-door landing page** | Publish the [landing copy](positioning.md#6-landing-page-messaging) with 2 headline variants and a "Join waitlist / Book a demo" form. Track which value block gets clicks (self-hosted vs. no-preview vs. cost) | About $500 ads plus 2 days | ≥5% visitor → waitlist. A clear winner among value props |
| 4 | **Pricing interviews** | 15–20 interviews (Van Westendorp questions plus "what do you pay for QA and testing today?"). Test $299 Team and $25K Enterprise anchors against QA Wolf $1/run, Bug0 $2,500/mo and Momentic $500/mo | About 2 weeks | Median "too cheap / too expensive" range includes our tiers. ≥5 verbal commitments |
| 5 | **Self-host demand check** | In every interview ask: "Would you pay for this if it ran only in our cloud?" | Free | If ≥60% say cloud-only is fine, lower the priority of self-hosted polish |

## 5. Messaging guardrails
- Never claim "the only tool that builds your app". CodeRabbit Verify, Ito and Aikido also do. Claim "**builds your app on your own runner**".
- Mark competitor comparisons as ours (biased) and keep them factual and dated.
- Show cost per run openly. It's a differentiator against opaque metering.

→ Related: [risks](risks.md), [pricing](pricing.md), [Octomind lessons](../competitors/case-studies/octomind.md#lessons-for-august).
