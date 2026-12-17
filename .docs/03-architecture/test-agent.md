# AI test agent

> **TL;DR:**
> - **Deterministic by default, AI by exception.**
> - Approved flows are stored as Playwright code and replayed with **no LLM calls**.
> - The LLM is used to explore new flows, heal broken locators, judge fuzzy assertions, and triage.
> - Impact mode picks flows using per-flow code coverage recorded on earlier runs.

## Concepts
| Term | Meaning |
|---|---|
| **Flow** | A named user journey, e.g. "sign up → create project → invite member". It belongs to a repo. |
| **Flow version** | An immutable Playwright script + metadata for a flow. Status: `draft` (AI-explored), `approved`, `healed` (auto-fixed, pending review), `retired`. |
| **Step** | One action or assertion in a flow run. Captures a screenshot, DOM snapshot ref, console and network. |
| **Flow graph** | Pages (nodes) and actions (edges) discovered during exploration. Used to propose flows. |
| **Coverage map** | For each flow version, the set of source files executed while it ran. Used by impact mode. |

## Modes
| Mode | When | LLM? |
|---|---|---|
| **Replay** | An approved flow exists and its locators still match | No |
| **Heal** | A replay step fails because a locator didn't match (not because an assertion failed) | Yes, for that step only. Proposes a new locator, re-verifies it, and saves a `healed` version |
| **Explore** | First run on a repo, new routes in the diff, or a user request | Yes: plan and act, with step and token caps |
| **Judge** | An assertion needs semantic judgement ("error message is shown") | Yes, small model |

## Explore loop
1. **Observe:** URL, accessibility tree (pruned), visible text, and a screenshot only when needed (it costs tokens).
2. **Plan:** the LLM chooses the next action from a fixed **tool set**: `goto`, `click`, `fill`, `select`, `press`, `assert_visible`, `assert_text`, `wait_for`, `finish_flow`, `report_issue`.
3. **Act:** execute with Playwright, using **stable locators**, preferred in this order: `getByRole` → `getByLabel` → `getByTestId` → text → CSS (last resort).
4. **Record:** every action is appended as Playwright code. The finished flow becomes a `draft` version.
5. **Caps:** ≤ 40 steps per flow, ≤ 8 flows per explore run, plus a per-run token budget enforced by the LLM proxy. When a cap is hit, the run stops cleanly with partial results.

Tool-call arguments are validated with zod. Anything outside the tool set is rejected. The agent can only act on the browser inside the sandbox ([ADR-0007](../decisions/0007-ai-suggests-never-commits.md)).

## Login and test users
- Test users come from `august.yml` `users:`. They're created by seed scripts or directly in the sandbox DB.
- The login flow is recorded once per role, and its **storage state** (cookies, localStorage) is reused across flows.
- TOTP: a test seed in secrets generates codes. Email OTP and magic links are read from the Mailpit API.

## Impact mode
1. **Diff:** the files changed between the PR base and head.
2. **Coverage lookup:** flows whose coverage map intersects the changed files. Coverage is recorded during replay: browser JS coverage through Playwright, plus server coverage through the runtime (`NODE_V8_COVERAGE`, `coverage.py`, `go build -cover`) when the stack supports it.
3. **Heuristics when coverage is missing:** framework route conventions (Next.js `app/` paths → URLs), the import graph, shared components, and migrations or schema changes (→ all flows that touch the DB).
4. **Always add the smoke set** (default 3 flows, configurable).
5. **New routes** in the diff with no flow trigger a targeted **explore**.

## LLM gateway
- **Cloud:** the agent calls the control-plane **LLM gateway** with the per-run token. The gateway holds the provider key, enforces the run's budget, and records `llm_calls` (tokens, cost, purpose). Prompt caching is the agent's to request (`cache_control`); the gateway forwards the request unchanged, so cached prefixes stay stable. Built in 4.1 ([api](api.md#llm-gateway-built-in-41)).
- **Self-hosted:** the runner serves the same gateway route with the customer's own key and keeps the budget in memory, using the same model list, prices and policy (`runner/llm`). The agent never holds a provider key and has one code path (`agent/src/llm/gateway.ts`).
- Provider-agnostic interface (`LLM` in the agent); Claude by default, through Anthropic's SDK. Tiering: small model for judge and summaries, mid model for explore and heal, top model only for hard triage. The tiers, model IDs and prices live once in `runner/llm`, checked against Anthropic's pricing page on 2026-12-16; runners receive the tiers in their config.
- Prompts are versioned files (`agent/src/llm/prompts/*.md`) ([ai-safety](../rules/coding/ai-safety.md)).

## Capture (every flow run)
Screenshot per step · video (WebM) · Playwright trace (`trace.zip`) · console log · network HAR (bodies redacted) · per-step timing. Secrets are redacted in screenshots by masking inputs of type password and the selectors listed in config.
