# Dashboard (`apps/web/src/app/(app)`)

> **TL;DR:** opinionated, observability-style views: a runs list, a run waterfall, a flow viewer with evidence, a findings inbox and trends. No custom dashboard builder in the MVP ([positioning](../01-research/strategy/positioning.md#5-what-not-to-build-first)). Live updates come over SSE.

## Navigation
`/[org]` → **Runs** (default) · **Findings** · **Flows** · **Trends** · **Repos** · **Settings**. There's an org switcher top-left and a user menu top-right.

## Pages
| Route | Purpose | Key elements | Stories |
|---|---|---|---|
| `/[org]/onboarding` | First-run checklist | Connect GitHub → enable repo → set up config → first run | US-1–3 |
| `/[org]/runs` | All runs | Table: status pill, repo, PR/branch, SHA, trigger, duration, cost, findings counts. Filters; live rows | US-14 |
| `/[org]/runs/[run]` | **Run detail** | Header (status, PR link, SHA, mode cloud/self-hosted, cost) · **phase waterfall** (Gantt bars: boot, tests, flows, security, triage) · findings summary · flows list · logs tab · resolved config tab | US-15 |
| `/[org]/runs/[run]/flows/[flowRun]` | **Flow viewer** | Step list (✓/✗, duration) · large screenshot of the selected step · video player synced to the step · embedded Playwright trace viewer · console and network panels · "approve as test" | US-16, US-18 |
| `/[org]/findings` | Findings inbox | Grouped by kind/severity; new vs pre-existing; bulk triage; suppression scope dialog | US-12, US-17 |
| `/[org]/findings/[id]` | Finding detail | Repro steps, evidence gallery, suggested fix (copy button, never apply), history across runs | US-12 |
| `/[org]/flows` | Flow library per repo | Status (draft/approved/healed), last result, coverage files, export as Playwright | US-18 |
| `/[org]/trends` | Metrics | Pass rate, flake rate, median duration, cost per run, findings per week; per repo; 7/30/90-day ranges | US-19 |
| `/[org]/repos/[repo]/setup` | Repo setup wizard | Detection result → proposed `august.yml` diff → dry-run boot logs → secrets → "create file on GitHub" link | US-3, US-4 |
| `/[org]/settings/*` | Settings | General, members & invites, secrets, runners (API tokens), sessions, billing (placeholder) | US-5, US-20 |

## Data and state
- Server Components fetch the first render through the generated API client (with the session cookie forwarded).
- Client islands use **TanStack Query** for mutations and polling. Run detail subscribes to `GET …/runs/{run}/events` (SSE) and patches the query cache.
- The URL is the state for filters and tabs (shareable links).
- Artifacts load lazily through `GET …/artifacts/{id}` (302 to a presigned URL). Video and trace load only when their tab is opened.

## Empty, loading and error states
Every page defines all three: skeletons that match the layout, an empty state with the next action ("Enable a repo"), and an error state with a retry and the request ID for support.
