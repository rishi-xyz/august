# Dashboard (`apps/web/src/app/(app)`)

> **TL;DR:** opinionated, observability-style views: a runs list, a run waterfall, a flow viewer with evidence, a findings inbox and trends. No custom dashboard builder in the MVP ([positioning](../01-research/strategy/positioning.md#5-what-not-to-build-first)). Live updates come over SSE.

## Navigation
`/[org]` → **Runs** (default) · **Findings** · **Flows** · **Trends** · **Repos** · **Settings**. There's an org switcher top-left and a user menu top-right.

### The shell (built in 5.2)
- `src/app/(app)/[org]/layout.tsx` loads `GET /v1/me` once (React `cache`) and renders `AppShell`: top bar (wordmark, `OrgSwitcher`, `UserMenu`), sidebar (`OrgNav`) and the `main` landmark with a skip link. Org creation uses the same shell without a sidebar.
- **Navigation is data:** `src/config/nav.ts` (`orgNav`, `settingsNav`). A new page adds its entry there; an entry with `capability` is hidden from roles without it. `src/config/routes.ts` holds every route (`orgPath(slug, …)`).
- **Session in client components:** `SessionProvider` (from the layout) → `useSession()`, `useOrg()` (role and capabilities), `useApi()` (browser client with the CSRF token) and `useAction()` (pending state, error mapped once in `lib/api/errors.ts`, then `router.refresh()`).
- **Data:** server components use `serverApi()` / `getOrg()` from `src/lib/api/server.ts`; the client is typed from the generated OpenAPI `paths` (`src/lib/api/client.ts`). There is no client-side cache: a page that has to keep up re-reads its server data (`AutoRefresh` on a timer, `LiveRun` on a run's events).
- **Instant navigation:** with Cache Components and Partial Prefetching, a page never reads `params` or fetches outside `<Suspense>`. The page component renders a `Suspense` with a layout-shaped skeleton (`PageSkeleton`, `PanelSkeleton`) around an async child that reads them, as the settings pages do.
- **Built in 5.3:** `/[org]/settings/github` (connected accounts; the App's install flow returns here with `?github=` or `?error=`), `/[org]/repos` (connected repositories, runs on or off for `manage_repos`) and `/[org]/onboarding` (where a new org lands; its steps are worked out from what exists, nothing is stored). `/[org]/repos/[repo]/setup` proposes an `august.yml` and shows it as a diff with its reasons, warnings and secret names; it refreshes its server data while a proposal is pending. The dry-run boot is 5.8, storing secrets 5.7.
- **Built in 5.4:** `/[org]/runs` (filters by repository and status in the URL, older pages by cursor, refreshed every 5 s while a listed run is going) and `/[org]/runs/[run]` (facts with GitHub links, `PhaseWaterfall`, open findings with their details, flows played, Stop run).
  - **Live:** `followRun` (`src/lib/run-events.ts`) holds the run's event stream only while the tab is visible, since browsers allow few connections per site, and `LiveRun` refreshes the page on each event. Between events, running bars and times count up in the browser from the server's clock (`useNow`).
  - **Waterfall:** the axis starts when the run started; time spent queued is left out because it could dwarf the phases. It is a table, so everything a bar shows is also text; on narrow screens only the text stays. A phase cut short by the end of its run shows as Stopped.
  - **Not there yet:** the resolved config, which the API does not store.
- **Built in 5.6:** `/[org]/findings`, the inbox: one row per problem from the newest run of each branch and pull request, grouped by kind, with status, repository and kind filters in the URL. Someone with `triage` selects findings and acknowledges them, calls them not a bug (this run, every run of the repository, or the whole flow; the last two need a reason) or reopens them. `/[org]/findings/[finding]` adds evidence, a link to the flow's recordings, and the runs that had it.
  - **Not there yet:** a list of suppressions. One can be lifted only from a finding it hid, so it stays once no run reports that finding.
- **Built in 5.9:** `/[org]/flows` (flows with the version runs replay, what waits for review and the last result; filter by repository) and `/[org]/flows/[flow]` (one version at a time, `?version=`: its script compared with the version it healed or would replace, covered files, approve for `triage`, export). The flow viewer links to the version it played. Every sidebar entry now has its page, so the `[section]` placeholder is gone.
- **Built in 5.8:** the setup wizard's "Try it" step: a person boots the proposed file in a sandbox, sees each boot step live (`LiveRun`) and gets the blocker, or that the app boots ([dry runs](../03-architecture/api.md#dry-runs-built-in-58)). The waterfall names the step an unfinished boot is at.
- **Built in 5.7:** `/[org]/repos/[repo]/secrets` (set, replace, delete; a value is never shown again; names the proposed `august.yml` uses without a value are offered to fill in), `/[org]/settings/runners` (runner tokens; a new one is shown once) and `/[org]/settings/billing` (the plan only, until billing is built). Secrets sit with their repository, not in the settings, because they belong to one.
- **Built in 4.10:** `/[org]/settings/models` (owners and admins): the model for each task, the org's own provider, key, models and prices, a check of each model, and the way back to August's default. A stored key is never shown.
- **Built in 5.6:** `/[org]/trends`: figures for the range, one chart per measure (`TrendChart`, our own HTML and SVG, no chart library) and every number in a table. Rates and the median are of runs that passed or failed; a day without any is a gap, not a zero. Free keeps runs for 7 days, so the page says when a range reaches further back.
- **Built in 5.5:** `/[org]/runs/[run]/flows/[flowRun]`, the flow viewer. It opens on the step that failed, with its screenshot and error; the video moves to the selected step (roughly: a step's place is the sum of the steps before it).
  - Screenshots and video load from `GET …/artifacts/{id}/download` (`artifactHref`), a redirect to storage. Console and network logs are read on the server (`readArtifact`, first 256 KB, HAR up to 5 MB) only when `?show=` asks for them, so storage needs no CORS rule.
  - **The trace is a download, not an embedded viewer.** Playwright's viewer replays the tested app's DOM; on the dashboard's origin that would put untrusted pages next to the session (threat T23). Embedding it needs an origin of its own.
- **Built in 5.10:** the run page leads with its verdict and up to three flows with their screenshots (failed ones, else newly found ones), then findings, timeline and flows; a frame opens the flow viewer on that step (`?step=`). A failed flow's finding shows the same strip. A version is reviewed as sentences, with a warning when it never checks a result. Filters apply on change (a button remains without JavaScript), and times read "5 min ago" with the exact time on hover (`TimeAgo`).
- Settings so far: **General** (rename for owners, plan, your role), **Members** (invite with a role, open invites with revoke, role changes, remove, leave), **Sessions** (revoke; this device signs out).

## Pages
| Route | Purpose | Key elements | Stories |
|---|---|---|---|
| `/[org]/onboarding` | First-run checklist | Connect GitHub → turn on a repo → first run | US-1–3 |
| `/[org]/runs` | All runs | Table: status pill, repo, PR/branch, SHA, trigger, duration, cost, findings counts. Filters; live rows | US-14 |
| `/[org]/runs/[run]` | **Run detail** | Header (status, PR link, SHA, mode cloud/self-hosted, cost) · **phase waterfall** (Gantt bars: boot, tests, flows, security, triage) · findings summary · flows list · logs tab · resolved config tab | US-15 |
| `/[org]/runs/[run]/flows/[flowRun]` | **Flow viewer** | Step list (✓/✗, duration) · large screenshot of the selected step · video player synced to the step · Playwright trace (download) · console and network panels · link to the version in the flow library, where it is approved | US-16, US-18 |
| `/[org]/findings` | Findings inbox | Grouped by kind/severity; new vs pre-existing; bulk triage; suppression scope dialog | US-12, US-17 |
| `/[org]/findings/[id]` | Finding detail | Repro steps, evidence gallery, suggested fix (copy button, never apply), history across runs | US-12 |
| `/[org]/flows` | Flow library | Replayed version, versions to review, last result, per repository | US-18 |
| `/[org]/flows/[flow]` | A flow's versions | Script diff, coverage files, approve, export as Playwright | US-18 |
| `/[org]/trends` | Metrics | Pass rate, flake rate, median duration, cost per run, findings per week; per repo; 7/30/90-day ranges | US-19 |
| `/[org]/repos/[repo]/setup` | Repo setup wizard | Detection result → proposed `august.yml` diff → secrets → dry run → "create file on GitHub" link | US-3, US-4 |
| `/[org]/repos/[repo]/secrets` | Repo secrets | Names and dates; set, replace, delete | US-4 |
| `/[org]/settings/*` | Settings | General, members & invites, GitHub, AI models, runners (API tokens), billing (placeholder), sessions | US-5, US-20 |

## Data and state
- Server Components fetch the first render through the generated API client (with the session cookie forwarded).
- Client islands mutate through `useAction()` and then `router.refresh()`. Run detail subscribes to `GET …/runs/{run}/events` (SSE), which only says that something changed, and refreshes the same way.
- The URL is the state for filters and tabs (shareable links).
- Artifacts load lazily through `GET …/artifacts/{id}` (302 to a presigned URL). Video and trace load only when their tab is opened.

## Empty, loading and error states
Every page defines all three: skeletons that match the layout, an empty state with the next action ("Enable a repo"), and an error state with a retry and the request ID for support.
