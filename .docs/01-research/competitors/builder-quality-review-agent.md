# Builder.io — Quality Review Agent

> **TL;DR:** Builder.io (visual dev and AI coding platform) launched a **Quality Review Agent** on 2026-04-30. On every GitHub PR, an agent opens the product in a real browser, tests critical flows, edge cases and regressions, and pairs that with code review. Each issue has a "Fix in Builder" button that pushes fixes back to the PR. **Threat: medium.** It's bundled into the Builder ecosystem (QA runs only for PRs created by Builder users). Pushing fixes is exactly what we choose *not* to do.

| Field | Detail |
|---|---|
| **What it does** | Browser QA plus code review on the same diff. High-severity issues block merge. Bug replays include agent reasoning, network calls and console output (P, launch blog) |
| **Trigger** | PR opened (GitHub only). Local-branch runs from Claude Code, Codex or Cursor are "coming soon" (P) |
| **Builds app or needs URL?** | **Unknown.** "Loads your product in a real browser", with no detail on preview vs. hosted build (P) |
| **Test types** | Critical flows, edge cases (empty states, invalid input, rate limits, errors), regression. Code review. No DAST. |
| **App types** | Web |
| **Deployment** | SaaS |
| **Pricing** | Not public. Enterprise trial by request (P) |
| **Funding and stage** | Builder.io is a late-stage private company. Funding was not researched for this doc (not public in our sources). |
| **Notable customers** | Not stated for the agent |

## Strengths
- Diff-aware test planning from the PR title, description and diff.
- Rich evidence: replay, reasoning, network and console.
- Severity-based merge gating.

## Limitations
- QA only runs on PRs created by Builder users, and isn't available to CLI-only users (P, docs).
- GitHub only.
- It auto-pushes fixes, which some teams won't accept.

## User complaints
None found.

## Relevance to August
Its evidence format (replay, network, console) matches ours, and its severity-based gating is a good UX pattern. It's tied to Builder's ecosystem, so it's not a general competitor for non-Builder teams.

Sources: [Builder launch blog 2026-04-30](https://builder.io/blog/announcing-quality-review-agent), [Builder docs: quality review](https://www.builder.io/c/docs/quality-review), [Enable review agent](https://www.builder.io/c/docs/enable-review-agent), [Agent productivity quality debt](https://www.builder.io/blog/agent-productivity-is-creating-a-quality-debt).
