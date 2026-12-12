# TesterArmy → e2e

> **TL;DR:** TesterArmy (YC P26) launched a hosted AI QA agent that tested PR previews. In late 2026 it **wound down the hosted product** (new sign-ups closed; customers served until 2027-01-15). The same team now builds **`e2e`**, an **Apache-2.0 open-source** agentic test framework. It has deterministic steps, natural-language agent steps whose verified steps **replay from cache with no model call**, `e2e explore`, an MCP server, and a PR comment integration. It raised an **$8M seed** (announced around 2026-11-03). **Threat: high as a free building block and as an open-source mindshare competitor.** It is the closest existing implementation of our "cached replay" hypothesis, and it is free.

| Field | Detail |
|---|---|
| **What it does** | A TypeScript E2E runner. Each test can be deterministic, agent-driven from natural-language goals, or mixed. Includes `e2e explore` (exploratory bug bash) and `e2e mcp` for coding agents (P, e2e.com) |
| **Trigger** | Runs wherever you run it (local, CI). CI mode is automatic. `@e2e-dev/github` posts one PR comment per run (P) |
| **Builds app or needs URL?** | **You start the app.** It's a framework, not a build service |
| **Test types** | Functional E2E and exploratory. No security. Visual, a11y and performance unknown. |
| **App types** | Web (Chromium, Firefox, WebKit through Playwright), iOS simulators, Android emulators, physical devices. Desktop mentioned (P) |
| **Deployment** | Self-run, open source (**Apache-2.0**, github.com/e2e-inc/e2e, about 15.1K stars, created 2026-07-22, pushed 2026-12-12 per GitHub API). BYO model, and v0.23 can run agent steps through an existing Claude Code or Codex login over ACP (InfoQ 2026-12-02, S) |
| **Pricing** | Framework free. Planned revenue from testing infrastructure, enterprise deployments and services (S). Hosted TesterArmy had a free tier with 5 runs (S). |
| **Funding and stage** | YC P26. €1M pre-seed (The Recursive, S). **$8M seed** reported with the rename (InfoQ, S; Dealroom lists €7M) |
| **Notable customers** | Expo blog on "agentic CI for Expo apps with TesterArmy" (P, Expo) |

## Strengths
- Open source and permissively licensed, with fast adoption: 1.5M+ npm downloads and 12K stars within about 2 months, per InfoQ.
- **Plan once, replay deterministically.** That's the cost model we want.
- Web and mobile from day one. Coding-agent native (MCP, ACP).

## Limitations
- Doesn't build or boot apps, run security, or provide a hosted dashboard (yet).
- Pre-1.0. Node 24.8+. Windows only through WSL.
- Hosted-product shutdown is a trust signal: the pivot left customers to rewrite tests.

## User complaints
- HN Launch (TesterArmy) commenters raised flakiness fears ("no tests are better than unreliable tests"), and network simulation was "not yet" supported (S, secondhand write-up).

## Relevance to August
1. **Validates** cached agent-step replay (hypothesis d) and an open-source-runner go-to-market (hypothesis f).
2. **Commoditizes** the runner layer. If we open-source our runner, we compete with a funded, permissive project. **Option to evaluate:** build on or interoperate with `e2e` or Playwright for test execution, and focus our value on sandbox build, security and the dashboard.
3. TesterArmy's pivot shows that a hosted QA agent alone was not enough to sustain the business.

Sources: [tester.army (winding down)](https://tester.army/), [e2e.com](https://e2e.com/), [InfoQ 2026-12-02](https://www.infoq.com/news/2026/12/e2e-agent-tests/), [Dealroom €7M](https://dealroom.co/news/169307-e2e-raises-7m-to-build-open-source-testing-for-the-ai-coding-era/), [The Recursive €1M](https://therecursive.com/yc-proven-testerarmy-raises-eur1m-for-ai-agents-that-test-software), [Launch HN](https://hn.svelte.dev/item/48586299), [Expo blog](https://expo.dev/blog/agentic-ci-for-expo-apps-with-testerarmy), [TesterArmy PR testing docs](https://tester.army/docs/run/pr-testing).
