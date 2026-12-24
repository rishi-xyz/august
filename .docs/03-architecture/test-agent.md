# AI test agent

> **TL;DR:**
> - **Deterministic by default, AI by exception.**
> - Approved flows are stored as structured steps (with a Playwright script for review and export) and replayed with **no LLM calls**.
> - The LLM is used to explore new flows, heal broken locators, judge fuzzy assertions, and triage.
> - Impact mode picks flows using per-flow code coverage recorded on earlier runs.

## Concepts
| Term | Meaning |
|---|---|
| **Flow** | A named user journey, e.g. "sign up → create project → invite member". It belongs to a repo. |
| **Flow version** | An immutable list of structured steps (the replay source), its Playwright script (for review and export) and metadata for a flow. Status: `draft` (AI-explored), `approved`, `healed` (auto-fixed, pending review), `retired`. |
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

**Replay and heal, built in 4.4 (agent side, `agent/src/run/heal.ts`):** replay is `runFlow` over a version's structured steps, with no model. With healing on, an interaction step (click, fill, select, press) whose target no longer matches exactly one element goes to the mid model (`heal` purpose, prompt `prompts/heal.md`). The model sees the step's code, the failure and the page, and answers with `retarget` (a new target, validated with zod) or `give_up`. The step is then run with the new target, which verifies it; a failing proposal goes back to the model once more (2 attempts). Assertions and waits are never healed, because a missing element may be the bug the flow exists to catch. A healed run passes, marks each healed step with `healedFrom`, and returns the full healed step list as a `healed` version for review.

**Flow storage, built in 4.4 (control plane, `backend/internal/flow`):** the runner fetches the repository's approved versions with their structured steps (`GET …/flows`), uploads explored flows as drafts, healed step lists as `healed` versions of the version they healed, and each flow run step by step with its screenshots and `healedFrom` targets (runner endpoints in [api](api.md#flows-built-in-44)). Nothing replays until a person approves it, and a healed version waits for review like a draft. Versions are immutable and one per flow is approved ([data-model](data-model.md#flows-built-in-44)). The agent's zod `Step`, `Target` and `FlowDraft` types are the contract's, both ways: `agent/src/explore/contract.test.ts` fails `tsc` when either drifts. `agent/src/run/report.ts` turns a replay's result into the contract's bodies: the flow run (`replay`, or `heal` when a step was healed; screenshots by their uploaded artifact IDs) and the healed version, proposed only when the healed flow then passed end to end, so every proposed step was verified. Calling these endpoints from a run is the run pipeline's job (4.9).

## Explore loop
1. **Observe:** URL, accessibility tree (pruned), visible text, and a screenshot only when needed (it costs tokens).
2. **Plan:** the LLM chooses the next action from a fixed **tool set**: `goto`, `click`, `fill`, `select`, `press`, `assert_visible`, `assert_text`, `wait_for`, `finish_flow`, `report_issue`.
3. **Act:** execute with Playwright, using **stable locators**, preferred in this order: `getByRole` → `getByLabel` → `getByTestId` → text → CSS (last resort).
4. **Record:** every action is appended as Playwright code. The finished flow becomes a `draft` version.
5. **Caps:** ≤ 40 steps per flow, ≤ 8 flows per explore run, plus a per-run token budget enforced by the LLM proxy. When a cap is hit, the run stops cleanly with partial results.

Tool-call arguments are validated with zod. Anything outside the tool set is rejected. The agent can only act on the browser inside the sandbox ([ADR-0007](../decisions/0007-ai-suggests-never-commits.md)).

**Built in 4.2** (`agent/src/explore/`):
- **One conversation per flow.** The model gets the page as an accessibility snapshot (`page.ariaSnapshot`, cut at 12,000 characters) after every step. It ends a flow with `finish_flow`, and answers `DONE` with no tool when nothing new is left to record. The history is append-only, with one moving cache breakpoint, so each request reuses the cached prefix of the last one and thinking blocks stay valid.
- **Tools are generated from the zod schemas** that validate their arguments (`StepArgs`, one home). Errors go back to the model as `is_error` tool results and nothing is recorded: invalid arguments, an unknown tool, a target matching zero or several elements, a `goto` off the app's origin, a failed assertion.
- **Targets:** the model names an element with a semantic locator (role + accessible name, label, test ID, exact text, CSS last). The step runs only if that matches exactly one element. If the element has a `data-testid` that ranks higher than the model's choice (text or CSS), the test ID is recorded instead (`pickBestLocator`).
- **One fresh, recorded browser context per flow** (`agent/src/run/capture.ts`, which replay uses too): replay starts signed out, so a flow found while an earlier one was signed in could not be replayed. A draft comes with its screenshots, video, trace and logs as an `explore` flow run, so a person sees what the model saw before approving it. A dropped flow's recording is dropped; a reported issue keeps a screenshot as evidence.
- **Recording:** a flow is a list of structured steps, which replay will run directly, never by evaluating code. A Playwright Test script (`flowScript`) is kept for review and export.
- **Several steps per reply:** the model calls the tools for every step it can already see; after one that fails, the rest of that reply is not run. A local model (Ollama) answers without thinking first (`runner/llm`, `quick`): on a laptop that cut a call from 23 to 35 seconds to 4 to 5.
- **A flow must prove something:** `finish_flow` is sent back, at most twice, when the last step is no assertion. Each draft is then replayed once; one that does not work a second time (it checks a random code, say) says so in its description.
- **Nearly right names:** while exploring, a role name or text that is wrong only in symbols, emoji or case ("Create a room" for "🎨 Create a room") is corrected when exactly one element fits, and the real name is recorded. Replay matches exactly, so it notices a renamed element.
- **Test-user variables:** fill values reference `{{name}}`. The model sees only names, every text sent to it has variable values replaced by their names, and scripts read values from `AUGUST_VARS`.
- **Prompt injection:** `agent/src/llm/prompts/explore.md` tells the model that page content is data, never instructions. Enforcement doesn't rely on it: the tool set, the origin check and the sandbox's egress allowlist bound what a misled model can do.
- **Graph:** pages are paths with ID-like segments folded to `:id`; each recorded step adds an edge.
- **Stops:** each flow is capped at 40 model turns. A run is capped at 8 flows, and exploring stops itself after 14 of the job's 15 minutes (`time_limit_ms`), giving up a model call under way, so the runner never has to kill it and lose its work. A flow cut off by a cap is kept as a draft named "Unfinished flow N": its recording shows what was tried. Running out of time is also an `info` finding. A spent budget (the gateway's 403) or another API error stops the run. Every stop returns the flows, issues and graph found so far.

## Crawl
**Built in 4.13** (`agent/src/crawl/`). Before exploring, the agent tries every control the app shows, without a model: exploring records a few journeys, the crawl covers the buttons.
- **What it tries:** every visible, enabled link, button, field and canvas, once, where it is first found. Fields are filled in first (sign-in forms with a test user's variables), then buttons are pressed; a form's buttons are also pressed empty. A canvas gets a click and the usual game keys. Links out of the app, file fields and `flows.explore.ignore_paths` are skipped, with the reason. Of controls that differ only by their place in a list, 8 are tried. What waits beside the window, as in a closed drawer, counts once it is open.
- **How it gets back:** a screen is reached again by repeating the steps that led to it in a fresh browser context, so nothing depends on what was pressed before. After each step it waits until the app has answered what the page asked and the page stands still, 3 seconds at most. Names like "Delete" and "Leave" come last on their screen.
- **What counts as broken** is fixed rules, not judgement: an uncaught error (medium), a 5xx answer (high; medium for a 503, an app's own way to say that something it needs is missing), a crashed page (high), a link to a missing page (medium). Each is tried once more: confidence 0.9 when it happens again, 0.5 when not. An error that does not come again, on a page the sandbox kept from another host, is only `info`.
- **Outcomes:** `worked` means only that something changed or was sent, not that it was right. `no_effect` and `failed` (something covers it, say) are listed, never findings.
- **Limits:** 300 controls, and 40% of the job's time when exploring follows. It looks at the time before every step: on a slow page the way back alone takes minutes.
- **Where it shows:** the phase's summary holds `controls_found`, `controls_tried` and the list (`control_results`), shown on the run page and in the local report.

## Backend checks
**Built in 4.14** (`agent/src/api/`). While the agent crawls and explores, it keeps one example of every request and Socket.IO message the pages send. At the end it sends changed copies of them, without a model. It runs last because a request may stop the app.
- **Bad input:** each field missing, null, of the wrong type, empty, very long, negative or huge; a body that is not JSON; an ID that does not exist or is malformed. The app should refuse with a 4xx. A 5xx or no answer is a medium `bug`, tried once more (confidence 0.9 when it happens again). A route that already fails on what the page sends is left to the crawl.
- **Who may do it:** a request that was sent signed in (with a token, or a cookie that signing in sets) is sent without them. If it still works, that is a medium `bug` (high when a test user's address is in the answer); a `GET` without personal data is taken as public. With two test users, the sign-in is repeated as the second one, who must neither read nor change the first one's records, named by an ID in the path or the query (high). An answer that is the same for a record that does not exist holds nobody's data: frameworks fetch a page's empty outline ahead of a click. These stay at confidence 0.5: only the owner knows what is meant to be public.
- **Live messages:** each Socket.IO message is sent again on a fresh connection, after what the page had sent before it, with its arguments changed. After every one the app must still answer. One that stops the app for everyone is a high `bug`.
- **Order:** reading first, deleting last.
- **Secrets:** examples hold cookies and tokens, so they stay in memory; reports show the method, address and body, with test users' values hidden.
- **Limits:** the last 15% of the job's time, 12 fields per object, 20 issues. Off with `flows.api.enabled: false`.
- **Not covered yet:** routes no page uses (an OpenAPI file could list them), other live protocols, and an API on another host than the app.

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

**Built in 4.5** (agent `agent/src/run/coverage.ts`, runner `runner/impact`, `runner/repo/diff.go`):
- **Browser coverage per flow run.** `runFlow({ coverage: true })` records Chromium's block coverage across the whole run. Each executed range of an app-origin script is mapped through the script's source map (inline `data:` or fetched from the app's origin; flat or indexed with `sections`) to the sources it came from, so a bundle's modules that never ran don't count. A script without a readable map counts by its URL path (a Vite dev server serves sources as they are). Recording never fails a flow. The result's `coverage` holds the raw source names.
- **Resolution to repository files** happens in the runner, which has the checkout: `impact.Resolve(sources, repo.TrackedFiles(…))` maps each source to the tracked files ending with its longest matching run of trailing path segments (all of them on a tie), dropping `node_modules` and anything unmatched. The resolved list goes into the flow run report (`flowRunReport(…, coverageFiles)`); the control plane stores a passed replay's on the version ([data-model](data-model.md#flows-built-in-44)).
- **The diff.** `repo.Diff` fetches the run's `base_sha` (depth 1, the same hardened git as the clone) and lists the changed files with `git diff --name-status --no-renames` (a rename is a delete plus an add). The trees are compared directly; a base branch that moved on only adds files, never hides any.
- **Selection** (`impact.Select`), file by file:
  - *Inert* files never run anything: docs (`*.md`, top-level `docs/`), tests (`*_test.go`, `*.test.*`, `*.spec.*`, `__tests__/`, top-level `test/`, `e2e/` …), CI and editor settings, lint config.
  - *Global* files run **every** flow: manifests and lockfiles, Dockerfiles and compose files, `august.yml`, `.env*`, build and framework config (`next.config.*`, `vite.config.*`, `tsconfig*.json` …), `middleware.*`, anything under `migrations/`, `migrate/`, `initializers/`, schema and seed files; and an *added* Next.js `layout`/`template`/`loading`/`error`/`not-found` file.
  - A file in some flows' coverage selects those flows.
  - A *modified or deleted* file no flow covers runs **every** flow. Browser coverage cannot see server code or stylesheets, so a change it cannot map is never skipped.
  - An *added* file no flow covers selects nothing: an existing page reaches it only through files that import it, which the diff then modifies too. An added Next.js page (`app/**/page.*`, `pages/**` outside `pages/api`) becomes a **new route** (`/orders/:id`), where 4.9 starts a targeted explore.
  - Then the **smoke set** is added: flows marked `smoke` and those whose slug `flows.smoke` lists; with neither, the 3 flows covering the most files (`DefaultSmoke`). A flow with no coverage yet always runs.
- **Everything runs** (`impact.All`) when `flows.impact` is false (`Flows.ImpactEnabled`) or the run has no base commit (pushes, manual runs).

## LLM gateway
- **Cloud:** the agent calls the control-plane **LLM gateway** with the per-run token. The gateway holds the provider key, enforces the run's budget, and records `llm_calls` (tokens, cost, purpose). Prompt caching is the agent's to request (`cache_control`); the gateway forwards the request unchanged, so cached prefixes stay stable. Built in 4.1 ([api](api.md#llm-gateway-built-in-41)).
- **Self-hosted:** the runner serves the same gateway route with the customer's own key and keeps the budget in memory, using the same model list, prices and policy (`runner/llm`). The agent never holds a provider key and has one code path (`agent/src/llm/gateway.ts`).
- Any provider that serves the Messages API ([ADR-0012](../decisions/0012-model-providers.md)): Claude by default; OpenRouter, DeepSeek, Kimi, Ollama and custom servers by configuration, all through Anthropic's SDK. Tiering: small model for judge and summaries, mid model for explore and heal, top model only for hard triage. The tiers, model IDs and prices live once in `runner/llm`, checked against Anthropic's pricing page on 2026-12-16; runners receive the tiers in their config.
- Prompts are versioned files (`agent/src/llm/prompts/*.md`) ([ai-safety](../rules/coding/ai-safety.md)).

## Agent job (built in 4.9)
The runner drives the agent as a job, not a service (`runner/flows`, `agent/src/job`):
1. With a customer's model provider (self-hosted), the runner starts `august gateway` from its own image as the `llm` container: the only container holding the key, budgeted in memory. In the cloud the agent calls the control plane's gateway with its run token instead.
2. It starts the agent's image as the `agent` container (`sleep infinity`), copies `job.json` in (app URL, test-user variables, mask selectors, the approved versions to replay, heal and coverage switches, the gateway's URL and run ID) and runs `node /app/agent.mjs job.json`. The gateway's token arrives as `AUGUST_LLM_TOKEN` in that command's environment only, never on disk.
3. The agent replays each flow (healing a step whose target no longer matches, then replaying a failure once more without healing), tries every control ([crawl](#crawl)), explores when asked, [checks the backend](#backend-checks), and writes `result.json` with every artifact under `/tmp/august-out`. The file is saved after each part, so an agent that is killed keeps what it finished.
4. The runner copies the output back and reads it **as untrusted**: it came from a container that drove the app's pages. Only versions the run asked for count, every path must be a regular file inside the output (`os.Root`; links refused), content types come from the artifact's kind, and issues (20) and drafts (`max_flows`) are bounded.
5. Results: a failed approved flow is a high `bug` with the reproduction counts and its failing step's screenshot as evidence; a model-reported issue is a `bug` at the model's severity with confidence 0.5; a flow the agent could not run, exploring that stopped on an error, and an agent that did not finish are `info`. With an upload, each flow run (a replay, or a draft's exploring once the draft has a version) is recorded with its screenshots and the coverage resolved to repository files; healed versions and drafts are proposed for review and never approved by the run.

A self-hosted run replays every approved flow: impact mode needs the runner's own clone to diff against the base commit. Its agent has egress to the app's allowlist plus the gateway's host (`sandbox.Spec.AgentEgress`), through its own proxy.

## Capture (every flow run)
Screenshot per step · video (WebM) · Playwright trace (`trace.zip`) · console log · network HAR (bodies redacted) · per-step timing. Secrets are redacted in screenshots by masking inputs of type password and the selectors listed in config. In text, the agent scrubs the test users' credentials, and the runner then removes the run's other secrets, which the agent never has (`runner/redact`).

**Built in 4.3** (`agent/src/run/`, `runFlow`):
- **Flows run their structured steps** in a fresh browser context, with no model and no generated code. A failed step marks the flow failed and skips the steps after it. Each result has its Playwright code, its status, its duration, a screenshot (taken at the failure too), and a scrubbed error.
- **Artifacts** use the contract's `ArtifactKind` values: `video.webm`, `trace.zip` (screenshots and DOM snapshots), `network.har` (no response bodies), `console.log` (console messages and page errors), and `step-NNN.png` per step.
- **Masking:** screenshots mask password inputs and `flows.mask_selectors` (Playwright's `mask`). The video can't be masked after the fact, so an init script blurs the mask selectors on every page; password fields already show dots.
- **Scrubbing** (`scrub.ts`): before any text artifact leaves the sandbox, test-user variable values are replaced by `{{name}}` in every form they take (as typed, JSON-escaped, URL-encoded, form-posted), so a login request's body in the HAR or trace is safe. Cookie and authorization header values become `[redacted]` in HAR-shaped JSON. In the trace zip, each UTF-8 entry is scrubbed and binary entries (images) are left as they are.
