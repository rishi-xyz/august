# Product vision — August

> **TL;DR:** AI coding agents now write a large share of pull requests, but verification has not kept up. August is a PR check that actually runs your app. It builds the commit in a throwaway sandbox with its own database, seed data and test users, then an AI agent tests it like a careful QA engineer and security reviewer would. It posts evidence to the PR and only *suggests* fixes. It runs in our cloud or on your own CI runner.

Status: draft v1, 2026-12-12. Codename "August"; the final name is still to be decided.

## 1. The problem

- **More code, same review capacity.** Secondary reports of GitHub's Octoverse 2026 say more than 40% of PRs in Sept 2026 started from an agent-generated draft, up from 17% in March. DORA 2025 found that AI use raises throughput but still raises delivery instability. See [market overview](../01-research/market/market-overview.md#2-why-now).
- **Code review reads the diff but doesn't run it.** AI reviewers (CodeRabbit, Greptile, Graphite) comment on the diff. Many bugs only show up at runtime: broken flows, auth gaps, bad migrations, UI regressions.
- **Today's AI QA tools usually need a live URL.** Most need a deployed preview environment. Many teams have no full-stack per-PR previews with a backend and database, or don't trust them. QA.tech, CodeAnt, QA Wolf and Builder.io all test against a deployed app. See the [feature matrix](../01-research/analysis/feature-matrix.md).
- **QA and security are separate tools, run at separate times.** QA uses one vendor and one dashboard, AppSec another, and pentests happen yearly or per deploy.
- **Trust and cost.** LLM-driven tests can be flaky, noisy and expensive. Regulated teams often can't send source code to another SaaS.

## 2. The vision

> **Every commit gets a full QA and security pass, run on a real copy of the app, before a human looks at it. The pass is cheap enough to run on every push and trustworthy enough to gate merges.**

August is the verification layer for AI-speed development. A coding agent (or a human) writes the code. August proves it works, or shows exactly where it breaks.

## 3. The pipeline in plain words

1. **Trigger.** A developer pushes, and the GitHub App webhook or our GitHub Action starts a run.
2. **Clone.** We check out the repo at that exact commit.
3. **Build and boot.** We build the app in an isolated sandbox. The sandbox is either in our cloud or on the customer's own CI runner. It gets its own database, migrations, seed data and test users. Third-party services such as Stripe and email are replaced with test modes or stubs.
4. **Run what already exists.** We run the repo's existing test suites and collect their results.
5. **Explore.** An AI agent drives a real browser (Playwright) through the app's user flows. In *impact mode*, it tests only the flows the diff affects.
6. **Replay cheaply.** Approved flows are saved as deterministic Playwright scripts. On later runs we replay them without calling an LLM. The AI is called only when a flow is new or breaks.
7. **Check security and quality.** We run SAST, SCA and secrets scanning on the code, and a light DAST against our *own* sandbox (never production). We also check accessibility, performance and visual changes.
8. **Report.** We post a GitHub Check and a PR comment with the failing step, screenshots, video, Playwright trace, and console and network logs. We suggest a fix but never commit it.
9. **Observe over time.** The dashboard shows a run timeline waterfall, flakiness and pass-rate trends, and history per flow.
10. **Throw away.** The sandbox is destroyed. In self-hosted mode, code never leaves the customer's runner.

## 4. Principles

| Principle | What it means in practice |
|---|---|
| **AI suggests, never commits** | The agent acts only inside the throwaway sandbox. It never pushes, commits, merges, or touches real environments. Fixes are shown as suggestions that a human applies. |
| **Run the real thing** | Test a real build of the commit, not a mock or a guess from the diff. |
| **Deterministic by default, AI by exception** | Cached Playwright scripts are the default path. The LLM is the exception path, used for new flows, broken flows and triage. This keeps costs and flakiness low. |
| **Evidence over opinions** | Every finding carries reproducible evidence: steps, trace, video and logs. If we can't reproduce it, we don't call it a bug. |
| **Quiet by default** | A false positive costs more trust than a missed nit. Findings are ranked, deduplicated and confidence-scored. |
| **Your code, your runner** | Self-hosted mode has the same features as SaaS. Code and data stay on the customer's infrastructure. |
| **Own your tests** | Generated tests are standard Playwright code that customers can export and run without us. Octomind's shutdown showed why this matters ([case study](../01-research/competitors/case-studies/octomind.md)). |
| **Attack only what we own** | DAST and security probing run only against our own sandbox instance of the app, never production or third-party hosts. |

## 5. Scope over time

| Phase | Scope |
|---|---|
| **v1 (MVP)** | Web apps on GitHub. Common stacks (Node/Next.js, Python/Django, Ruby/Rails, Go) with Postgres, MySQL or Redis. Existing-test execution, browser exploration, cached replay, impact mode, SAST/SCA/secrets, basic a11y and web-vitals, PR Check and comment, run dashboard. |
| **v2** | APIs (contract and fuzz-style tests against the sandbox), deeper DAST, visual baselines, GitLab support. |
| **v3** | Mobile (iOS and Android builds in emulators). |
| **v4** | Desktop (Electron first). |

Long-term direction: web → API → mobile → desktop.

## 6. What August is not

- Not an AI coding agent. It does not write features or open fix PRs.
- Not a pentest firm or a full DAST product. It does light probing of its own sandbox only. Deep offensive security stays with Aikido, XBOW and similar tools.
- Not a managed QA service with humans in the loop, unlike QA Wolf, Bug0 or Checksum.
- Not a production monitoring tool.

## 7. Related docs

- [Positioning and ICP](../01-research/strategy/positioning.md)
- [Risks](../01-research/strategy/risks.md)
- [Pricing analysis](../01-research/strategy/pricing.md)
- [Docs index](../README.md)
