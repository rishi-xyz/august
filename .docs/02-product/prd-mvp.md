# PRD: August MVP

> **TL;DR:** for GitHub-based SaaS teams shipping web apps. On every PR, August boots the real app in a sandbox (our cloud or their runner), runs their tests, replays and explores the affected flows in a browser, runs baseline security scans, and posts evidence to the PR. Success means design partners **act on findings** and **trust the check enough to gate merges**.

- **Status:** draft v1, 2026-12-12
- **Owner:** project owner
- **Scope:** checklist phases 2–6

## 1. Goals
| # | Goal | Measured by |
|---|---|---|
| G1 | Boot most ICP repos with little setup | **≥ 70 %** of design-partner repos boot with zero or one `august.yml` edit |
| G2 | Findings people trust | **≥ 90 %** of reported bugs accepted as real (not marked "not a bug") |
| G3 | Fast enough for every PR | Median PR run **≤ 10 min** (cached replay path) |
| G4 | Cheap enough for the pricing | Median cached run cost **≤ $0.15** (see [pricing](../01-research/strategy/pricing.md)) |
| G5 | Value is visible | North star: **PRs where a finding was acted on**, per week |

## 2. Non-goals (MVP)
Mobile, desktop, API-only testing · deep DAST or pentesting · auto-fix commits ([ADR-0007](../decisions/0007-ai-suggests-never-commits.md)) · a pixel-perfect visual engine · a custom dashboard builder · GitLab/Bitbucket · SSO/SCIM · load testing · a human managed service. Source: [positioning, "What NOT to build"](../01-research/strategy/positioning.md#5-what-not-to-build-first).

## 3. Personas
| Persona | Role | Wants | Pain today |
|---|---|---|---|
| **Priya, staff engineer** (evaluator, daily user) | Owns CI and quality | A merge gate that catches runtime bugs with no flaky noise | E2E suite is flaky and stale; there are no per-PR previews |
| **Marcus, VP Engineering** (buyer) | Owns budget and delivery | Ship faster with AI agents without more incidents; pass customer security reviews | QA headcount doesn't scale; can't send code to more vendors |
| **Dev, product engineer** (PR author) | Writes code, often with AI agents | Quick, clear feedback on their PR with proof | Learns about broken flows from users |

## 4. User stories and acceptance criteria
### Onboarding and setup
| ID | Story | Acceptance criteria |
|---|---|---|
| US-1 | As Priya, I sign up with GitHub and create an org | GitHub OAuth (or an email magic link) works. The org is created with me as Owner. Lands on "Connect GitHub". |
| US-2 | I install the GitHub App on selected repos | The install flow returns to the dashboard and the selected repos are listed. The App has only the permissions in [github-integration](../03-architecture/github-integration.md). |
| US-3 | I get a proposed `august.yml` for a repo | Detection finds the stack, services, ports and test commands. The AI proposes a config, shown as a diff. When I approve it, August gives me a pre-filled GitHub "create file" link (or a copyable file) so **I** create the PR. The App stays read-only on repo contents ([ADR-0007](../decisions/0007-ai-suggests-never-commits.md)). |
| US-4 | I add test secrets and test users | Secrets are stored encrypted and never shown again in full. Test users are defined per role. |
| US-5 | I invite teammates with roles | Invite by email. Roles are Owner, Admin, Member and Viewer, with permissions as in [auth-and-rbac](../04-frontend/auth-and-rbac.md). |

### Runs
| ID | Story | Acceptance criteria |
|---|---|---|
| US-6 | As Dev, pushing to a PR starts a run automatically | A webhook triggers within 30 s. A GitHub Check shows "in progress" with a dashboard link. |
| US-7 | The app is built and booted in a sandbox | Boot follows `august.yml` or detection. If boot fails, the run ends with a **Blocker** finding naming exactly what's missing, not a generic failure. |
| US-8 | My existing tests run | The configured test commands run, and JUnit/TAP results are parsed into pass/fail per test. |
| US-9 | Affected flows are tested in a browser | In impact mode (the default), the flows mapped to changed files run, plus a smoke set. New or broken flows use the AI. Approved flows replay without an LLM. |
| US-10 | Baseline security runs | Semgrep, osv-scanner and gitleaks run, with findings **new in this diff** surfaced. A ZAP baseline runs against the sandbox only. |
| US-11 | I get one clear PR report | A Check conclusion (success / failure / neutral) plus one PR comment, updated in place: the top findings with severity, a screenshot and a "view run" link. |
| US-12 | Each finding has evidence | Steps to reproduce, the failing step screenshot, video, Playwright trace, console and network logs. A suggested fix as **text only**. |
| US-13 | Flaky results aren't reported as bugs | A failure is retried once on a deterministic replay. If it doesn't reproduce, it's marked **flaky**, not failed. |

### Dashboard
| ID | Story | Acceptance criteria |
|---|---|---|
| US-14 | I see all runs for my org | Run list filterable by repo, branch, status and date, updated live. |
| US-15 | I drill into a run | A waterfall of phases (boot, tests, flows, security, triage) with durations, and a status per phase. |
| US-16 | I replay a flow step by step | A step list with screenshots, video scrubbing, an embedded Playwright trace viewer and logs. |
| US-17 | I triage findings | Mark "not a bug" (with a suppression scope) or "acknowledged". Dedupe across runs. |
| US-18 | I approve flows to become tests | An explored flow can be approved, which saves it as a deterministic Playwright test and makes it **exportable**. |
| US-19 | I see trends | Pass rate, flake rate, median run time and cost per run, per repo, over time. |

### Self-hosted runner
| ID | Story | Acceptance criteria |
|---|---|---|
| US-20 | I run August in my own GitHub Actions | `uses: august-dev/action@v1` runs boot, tests, flows and scans on my runner. With an org token it uploads results only; without one it produces a local HTML report. |
| US-21 | I bring my own LLM key | Self-hosted runs can use my Anthropic/OpenAI/Bedrock key, so no code or prompts go to August. |

## 5. Plans (MVP billing comes in phase 7)
Free: OSS runner + **10 cloud runs/month** + 10 AI flow credits · Team $299/mo · Enterprise from about $25K/yr. Details in [pricing](../01-research/strategy/pricing.md).

## 6. Risks addressed in the MVP
Boot reliability (US-3, US-7, Blockers) · noise (US-13, US-17, reproduce-before-report) · cost (replay-first, budgets) · trust (self-hosted, suggest-only). See [risks](../01-research/strategy/risks.md).

## 7. Open questions
- The final product name, and so the Action name (`august-dev/action` is a placeholder).
- Email provider for magic links and invites (proposed: Resend or Postmark).
- The default impact-mode smoke set size (proposed: 3 flows).
