# CodeRabbit Verify — closest match to August

> **TL;DR:** **The most important competitor we found.** CodeRabbit is a leading AI code reviewer ($60M Series B, Sep 2025). It launched **Verify** in public beta on **2026-11-18**. Verify **builds the PR's app in its own isolated sandbox** from a setup script and snapshot, starts it with a startup script (migrations, seeding, services), writes scenarios from the diff, drives a browser (or CLI/HTTP), and reports bugs and "blockers" with screenshots and recordings to the PR. It is **cloud-only ("not available on self-hosted CodeRabbit deployments")** and has no security testing in Verify. **Threat: very high.** It covers hypotheses (a) and (c) and already has CodeRabbit's huge install base.

| Field | Detail |
|---|---|
| **What it does** | Runtime verification of PRs. An environment installs dependencies and starts the app. A snapshot is saved. Each run starts a fresh sandbox from the snapshot with the code under test checked out, starts the app, confirms readiness, writes scenarios from the diff and repo, then tests. Outcomes per scenario: Bugs, Blockers, Passed, Inconclusive (P, docs) |
| **Trigger** | `@coderabbitai verify` PR comment; auto on PR open (toggle); `coderabbit verify` CLI on local changes; coding agents through the CodeRabbit MCP server (P) |
| **Builds app or needs URL?** | **Builds it.** Setup script (runs at snapshot build) plus startup script (per run: migrations, seed, start DB/API/frontend, readiness check). Machine sizes S/M/L: 4/8/16 vCPU with 8/16/32 GB (P) |
| **Test types** | Browser scenarios, plus CLI and HTTP API when relevant. Proposes plain-English regression "user journeys" that teams approve and run on demand or on a schedule (S, launch coverage). No SAST/DAST in Verify (CodeRabbit's review has other checks). a11y and performance not mentioned |
| **App types** | "Web apps and services. Native mobile apps aren't supported." (P) |
| **Deployment** | **Cloud only** (P). Git: GitHub, GitLab, Bitbucket, Azure DevOps Services (P) |
| **Pricing** | "Free during your trial and billed by usage after it." Rates not published (P). Runs free during beta, and post-beta pricing unpublished as of late Nov 2026 (S) |
| **Funding and stage** | CodeRabbit: **$60M Series B** led by Scale Venture Partners at a $550M valuation (TechCrunch, 2025-09-16, S). A later $143M Series C at $1.5B was reported by a single outlet; unverified |
| **Notable customers** | CodeRabbit's install base (not quantified in our sources) |

## Strengths
- Distribution: it's a toggle inside a code reviewer many teams already run.
- Full-stack sandbox with startup scripts, auto-setup ("Let CodeRabbit set it up") and snapshots for fast boots.
- "Blockers" outcome (missing credentials, test data and so on) is a smart way to avoid false bugs.
- Hands findings to coding agents. Multi-VCS.

## Limitations
- Cloud-only, so code must go to CodeRabbit.
- No `.coderabbit.yaml` config (per-repo setup in the UI). Automatic runs only on PR open, not on later pushes.
- Docs warn that the tester can read secrets and that screenshots can expose them.
- No security scanning or DAST in Verify. No cached deterministic replay or flakiness dashboard documented.
- Beta. Pricing unknown.

## User complaints
Too new for meaningful reviews. A QA.tech blog (competitor-written) criticizes that "your own preview never gets tested", which is biased.

## Relevance to August
This changes our positioning. **"We build your app from the repo" can't be the headline differentiator.** CodeRabbit will own it for its existing users. What we keep:
1. **Self-hosted runner**: code never leaves. CodeRabbit explicitly doesn't offer this.
2. **Deterministic cached replay plus an observability dashboard**: a regression suite that gets cheaper over time, not a one-off per PR.
3. **QA plus light security in one run.**
4. **Existing-test execution** in the same sandbox.
5. **Better env handling**: seeded test users, third-party stubs, a 2FA/OAuth toolkit.

See [positioning](../../strategy/positioning.md).

Sources: [CodeRabbit Verify docs](https://docs.coderabbit.ai/verify), [Verify setup](https://docs.coderabbit.ai/verify/setup), [ExplainX launch coverage](https://explainx.ai/blog/coderabbit-verify-agentic-qa-public-beta-november-2026), [Daily AI Brief](https://dailyaibrief.com/news/coderabbit-launches-verify-application-testing-4lq6Ppvw), [TestMu CodeRabbit pricing (competitor-written)](https://www.testmuai.com/blog/coderabbit-pricing/), [TechCrunch Series B](https://techcrunch.com/2025/09/16/coderabbit-raises-60m-valuing-the-2-year-old-ai-code-review-startup-at-550m/), [QA.tech blog (competitor-written)](https://qa.tech/blog/best-pull-request-testing-tools).
