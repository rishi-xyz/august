# Gap analysis and positioning

> **Status: confirmed by owner on 2026-12-12.** Lead with "runs on your own runner + builds your real app". The runner is open source (Apache-2.0); the control plane, dashboard and hosted sandboxes are paid.

> **TL;DR**
> - **Strongest hypothesis:** (f) a self-hosted runner, **combined with** (a) building from the repo. Every sandbox builder we found (CodeRabbit Verify, Ito, Aikido) is cloud-only.
> - **(a) alone is no longer a differentiator.** CodeRabbit Verify launched it on 2026-11-18.
> - **(c) and (d) are table stakes.** We must have them, but we can't lead with them.
> - **(b) QA plus security:** a real gap, but a different buyer. Ship it as a bundled bonus, not the pitch.
> - **(e) dashboard:** a moderate gap. It helps retention more than acquisition.
> - **ICP:** 10–80-engineer SaaS teams on GitHub that ship web apps with heavy AI-agent coding, have no or weak full-stack previews, and care about code privacy.
> - **Position:** "The PR check that runs your real app, on your own runner if you want."

## 1. Hypotheses — verdicts with evidence

| # | Hypothesis | Verdict | Evidence | Implication |
|---|---|---|---|---|
| **a** | Build from the repo; no preview env needed | **Partly holds: real pain, but no longer unique** | Preview dependency is common. CodeAnt requires a "publicly reachable" HTTPS preview (P). QA.tech runs on previews (P). QA Wolf runs in preview envs (P). Full-stack previews cost money and effort (Bunnyshell $0.007/env-min; Uffizzi dormant). **But** CodeRabbit Verify (2026-11-18), Ito (2026), Aikido Sandbox Testing and SHIP all build from source (P). | Keep it as the core of the product, but compete on **quality of boot**: auto-detected DB, seed data, test users, third-party stubs, a high "boots on first try" rate. Don't headline "we build your app" alone. |
| **b** | One unified QA + security run | **Holds as a gap; weak as a wedge** | No player combines browser QA, SAST/SCA/secrets and DAST in one PR run (see the [matrix](../analysis/feature-matrix.md)). Aikido has security plus sandbox runtime tests but no browser. CodeAnt bundles review, SAST and preview QA. But security budgets sit with AppSec, and those vendors are heavily funded (Aikido $4B, XBOW >$1B). | Include baseline security in every run ("free extra findings"). Don't sell to security buyers in v1. Integrate with Aikido or Snyk later. |
| **c** | Change-impact mode | **Holds as table stakes** | Momentic (AI test selection $0.10/call), QA Wolf, Meticulous, Ito, CodeRabbit Verify, Builder QRA and Ranger all select by diff (P). | Must ship in v1. Not a differentiator. |
| **d** | Cached replay for low cost and less flakiness | **Holds; necessary, not unique** | e2e (cached agent steps, no model call), Bug0 (caching library), QA Wolf and Checksum (Playwright code), Meticulous (deterministic engine), Stagehand (caching) (P). HN commenters fear flaky AI tests (S). | Must ship. It's what makes our [pricing](pricing.md) work (about $0.10–0.13 per cached run vs. QA Wolf's $1 per run). Market it as "**AI only when something is new or broken**", not as a technical feature. |
| **e** | Observability-grade dashboard | **Partly holds** | AI QA tools offer per-run replay, video and screenshots (Builder, Ito, CodeRabbit). Trend and flakiness dashboards live in *separate* tools for *existing* suites (Currents, Datadog, BrowserStack, Cypress Cloud). Nobody merges both (matrix). No evidence buyers pick a tool for its dashboard. | Build a focused v1: run waterfall, failing step, trace, video, flake and pass-rate trends. Skip custom Grafana-style dashboards. It's a retention and consolidation feature. |
| **f** | Self-hosted or OSS runner for trust | **Holds most strongly when combined with (a)** | CodeRabbit Verify is "not available on self-hosted deployments" (P). Ito, QA.tech, CodeAnt and Builder are cloud. Ito pitches "zero data retention" for fintech, health and defense (P), which shows the trust concern is real. OSS is getting funded (e2e $8M seed; Autonoma BSL; Bug0 FSL). **Counterpoint:** Autonoma self-hosts for free but has little traction (about 260 stars), so self-hosting alone doesn't drive adoption. | Lead with "**build and test on your own runner: code never leaves**", combined with (a). Consider open-sourcing the runner (Apache-2.0) and charging for the control plane and dashboard. |

## 2. Ideal customer profile (ICP)

| Attribute | v1 ICP |
|---|---|
| Company | B2B SaaS, seed to Series C, **10–80 engineers** |
| Product | Web app (React/Next.js, Rails, Django or Node frontends with Postgres/MySQL/Redis), monorepo or few repos, on **GitHub** |
| Behavior | Heavy use of AI coding agents (Claude Code, Cursor, Codex, Copilot agent). PR volume rising faster than review capacity |
| Pain | No dedicated QA, or 1–2 QA engineers. Flaky or missing E2E. **No full-stack per-PR previews**, or previews share one staging DB |
| Trust trigger | Sells to enterprises or regulated industries (fintech, health, gov-tech), so has SOC 2 or customer security reviews and is reluctant to send source code to more SaaS vendors |
| Buyer | VP Eng or CTO (budget). Staff or platform engineer (evaluator) |
| Budget | $300–2,000/mo self-serve. $15K–50K/yr enterprise (below managed QA at about $30K–83K/yr) |
| Not ICP (v1) | Mobile-first apps, desktop apps, pure APIs, GitLab-only shops, and enterprises needing on-prem everything with procurement cycles longer than 6 months |

## 3. Positioning statement

> **For** engineering teams shipping AI-written code to web apps on GitHub,
> **August is** the pull-request check that actually runs your app:
> it builds every commit in a throwaway sandbox with its own database, seed data and test users, tests the affected flows in a real browser alongside your existing tests and baseline security scans, and posts evidence (trace, video, logs) to the PR.
> **Unlike** preview-URL testers (QA.tech, QA Wolf, CodeAnt), it needs no staging environment, **and unlike** cloud-only sandbox testers (CodeRabbit Verify, Ito), it can run entirely on your own CI runner, so your code never leaves.
> It **suggests** fixes but never commits them.

## 4. Top 3 differentiators

1. **Runs on your runner.** The same build, test and security run happens in our cloud *or* on the customer's GitHub Actions or self-hosted runner. Code and data stay inside their infrastructure, and only results metadata (or nothing) reaches us. No sandbox-building competitor offers this today.
2. **Boots real apps, not just frontends.** Auto-detected services, a DB per run, migrations, seed data, generated test users and stubbed third parties (Stripe test mode, an email catcher, OAuth mocks) give a high "boots on first try" rate. "Blockers" (missing env or data) are reported separately from bugs, a pattern CodeRabbit also uses. We should match it.
3. **Deterministic by default: cheap, quiet and owned.** Approved flows become plain Playwright tests that are exportable and readable. The LLM runs only for new or broken flows, so a typical PR run costs cents and customers own a growing regression suite plus a flake and pass-rate dashboard. Baseline security findings come in the same run at no extra cost.

## 5. What NOT to build first

| Don't build (v1) | Why |
|---|---|
| Mobile, desktop, API-first testing | Scope. Web first per the decisions already made |
| Deep DAST or agentic pentesting | Aikido, Snyk, Cycode, Invicti and XBOW own it with far more capital. Do only light ZAP against our sandbox |
| Auto-fix PRs or commits | Violates our principle. Competitors (Aikido, Builder) do it, and it's a differentiator for cautious teams that we don't |
| Pixel-perfect visual regression engine | Percy, Chromatic, Applitools and Meticulous. Do screenshot diffs per step only, and integrate later |
| Custom dashboard builder (Grafana-like) | Fixed, opinionated views first |
| Managed QA service (humans) | Kills margins. QA Wolf, Bug0 and Checksum already sell it |
| GitLab, Bitbucket, Azure DevOps | GitHub first |
| SSO/SCIM/audit logs | Wait for the first enterprise deal |
| Load and performance testing | Web vitals (Lighthouse) only |
| Our own browser-agent framework from scratch | Build on Playwright and MCP. Evaluate e2e ([building blocks](../competitors/groups/open-source-building-blocks.md)) |

## 6. Landing-page messaging

**Hero headline options**
1. "Every pull request, actually run."
2. "Your AI writes the code. August proves it works."
3. "QA for every commit. No staging required. Code never leaves."
4. "The PR check that boots your app, clicks every flow, and finds what code review can't."

**Sub-headline**
> August builds each commit in a throwaway sandbox, with its own database and test users, explores the affected flows in a real browser, runs your tests and security scans, and posts the evidence to your PR. Run it in our cloud or on your own CI runner.

**Value blocks**

| Block | Copy |
|---|---|
| **No preview environment needed** | Push code and we build it, migrate a fresh database, seed test users, and stub Stripe and email. If we can't boot it, we tell you exactly what's missing. |
| **Your code stays yours** | Run the whole pipeline on your own GitHub Actions or self-hosted runner. Same features, and nothing leaves your network. |
| **AI only when it matters** | Approved flows become plain Playwright tests that replay deterministically. The AI steps in only when a flow is new or breaks, so runs are fast, cheap and repeatable. |
| **Evidence, not opinions** | Every finding comes with the failing step, screenshots, video, Playwright trace, console and network logs. Plus baseline security and accessibility checks. August suggests the fix; you decide. |

**Proof points to collect (pre-launch):** "% of repos booted with zero config", median PR run time, false-positive rate on design-partner repos, and cost per run.

→ Next: [pricing](pricing.md), [risks](risks.md), [go-to-market](go-to-market.md).
