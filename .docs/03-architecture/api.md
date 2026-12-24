# API

> **TL;DR:** REST + JSON under `/v1`, defined in `api/openapi.yaml`, from which the Go server stubs and the TS/Go clients are generated. The dashboard uses a session cookie; runners use bearer tokens. Errors use RFC 9457 problem+json.

## Auth
| Caller | Credential | Scope |
|---|---|---|
| Dashboard | `HttpOnly; Secure; SameSite=Lax` session cookie, plus a CSRF token on mutations | User's memberships + role ([RBAC](../04-frontend/auth-and-rbac.md)) |
| Cloud runner | **Run token**: random, stored hashed, one run, expires at TTL | Only that run's runner endpoints, while it is booting or testing |
| Self-hosted runner | **Org API token** (`aug_…`, stored hashed, revocable), then the registered run's **run token** | The token only registers runs of that org's repos; the run token does the rest, as for a cloud run ([below](#org-api-tokens-and-self-hosted-runs-built-in-63)) |
| GitHub | HMAC-SHA256 webhook signature | `POST /v1/github/webhook` only |

## Auth endpoints
| Method & path | Purpose |
|---|---|
| `POST /v1/auth/magic-link` | Email a sign-in link (always 202; 429 past 5 per 15 min per address) |
| `POST /v1/auth/magic-link/verify` | Exchange the link's token for the session cookie |
| `GET /v1/auth/github/start` · `GET /v1/auth/github/callback` | GitHub OAuth (PKCE); the callback always redirects to the dashboard |
| `POST /v1/auth/logout` | End the session |
| `GET /v1/me/sessions` · `DELETE /v1/me/sessions/{id}` | List and revoke own sessions |
| `GET /v1/features` | Public: which optional features are configured (`github_sign_in`, `github_app`), so the dashboard hides "Continue with GitHub" when it would only fail. Outside `/v1/auth/`, so asking doesn't spend the sign-in rate limit (built in 5.2) |

The dashboard reaches the API through its `/api` rewrite, so GitHub's callback URLs are `<AUGUST_PUBLIC_URL>/api/v1/auth/github/callback` and `…/api/v1/github/install/callback` ([setup](github-integration.md#creating-the-github-app)).

## GitHub endpoints
| Method & path | Purpose | Role |
|---|---|---|
| `GET /v1/orgs/{org}/github/install` | Start connecting GitHub (browser navigation) | admin |
| `GET /v1/github/setup` · `GET /v1/github/install/callback` | Install flow redirects ([how it proves access](github-integration.md#connecting-an-org-built-in-checklist-25)) | signed in |
| `GET /v1/orgs/{org}/github/installations` | Connected GitHub accounts | viewer |
| `POST /v1/github/webhook` | GitHub App webhooks, signature-checked | – |

## Resources (dashboard)
| Method & path | Purpose | Min role |
|---|---|---|
| `GET /v1/me` | Current user + orgs + CSRF token | any |
| `POST /v1/orgs` · `GET/PATCH /v1/orgs/{org}` | Create (caller becomes owner) / read / rename an org | any / view / owner |
| `GET /v1/orgs/{org}/members` · `PATCH/DELETE …/members/{user}` | Members and roles (members join through invites) | view / admin |
| `GET/POST /v1/orgs/{org}/invites` · `DELETE …/invites/{id}` · `POST /v1/invites/accept` (token in the body, built in 2.10) | Invites ([rules](../04-frontend/auth-and-rbac.md#invites)) | admin / signed in as the invited address |
| `GET /v1/orgs/{org}/repos` · `PATCH …/repos/{repo_id}` | List connected repos; turn runs on or off | viewer / admin |
| `POST …/repos/{repo}/setup` · `GET …/repos/{repo}/setup` | Propose an `august.yml` (202, a job does it) and read the latest proposal ([below](#setup-proposals-built-in-53)) | admin |
| `POST …/repos/{repo}/setup/dry-run` | Boot the proposal the person has read (`setup_id`) in a sandbox ([below](#dry-runs-built-in-58)). 409 when it was replaced or a dry run is going | admin |
| `GET …/repos/{repo}/secrets` · `PUT/DELETE …/repos/{repo}/secrets/{name}` | A repository's secrets: names and dates only, a value is never returned. A value is text of at most 32 KB; at most 100 per repository ([storage](control-plane.md#secrets-at-rest)). Built in 5.7 | admin |
| `GET/PUT/DELETE …/models` · `POST …/models/check` | Whose AI models the org's cloud runs use: August's default, or the org's own provider, key, model per purpose and prices. The key is never returned. A check asks each model for one small tool call (20 per hour). Built in 4.10; see [below](#llm-gateway-built-in-41) | admin |
| `GET …/runs` · `GET …/runs/{run}` · `POST …/runs/{run}/cancel` · `POST …/repos/{repo}/runs` | Runs (built in 2.6): keyset-paged list (`repo_id`, `status`, `before`, `limit` ≤ 100, `next_before`) with open and new finding counts; one run comes with its phases and flow runs (5.4); a manual run starts at a branch's head, read through the App | viewer / member |
| `GET …/runs/{run}/events` | Server-Sent Events that say when the run changed (built in 5.4, [below](#run-events-built-in-54)) | viewer |
| `GET …/runs/{run}/flow-runs/{flow_run}` | One flow played in a run: its steps (code, time, error, screenshot, what was healed) and its recordings (video, trace, HAR, console log). Built in 5.5 | viewer |
| `GET …/runs/{run}/findings` | A run's findings, most severe first. Built in 5.4 | viewer |
| `GET …/findings` · `GET …/findings/{id}` · `PATCH …/findings` | The inbox: each problem once, from the newest run that tested each branch or pull request (first 200, filters `status`, `repo_id`, `kind`); one finding with evidence and history; triage up to 100 at once: open, acknowledged, or not a bug with a scope. Built in 5.6, see [triage rules](test-phases.md#triage-rules) | viewer / viewer / member |
| `GET …/flows` · `GET …/flows/{flow}/versions` · `POST …/versions/{v}/approve` · `GET …/versions/{v}/export` | Flows (by repo with `repo_id`); versions newest first; approve for replay (`triage` capability); download the Playwright script. Built in 4.4, see [flows](#flows-built-in-44) | viewer / member / viewer |
| `GET …/runs/{run}/artifacts` · `GET …/artifacts/{id}/download` | A run's uploaded artifacts; download = 302 to a 5-minute presigned URL, `Cache-Control: no-store` (built in 2.7) | viewer |
| `GET …/metrics` | Trends: runs, pass rate, flake rate, median time, cost and new problems for `range` = week, month or quarter, in total and per day or week (UTC), optionally for one `repo_id`. Computed from the runs, so it goes back only as far as the plan keeps them (`kept_days`). Built in 5.6 | viewer |
| `GET/POST /v1/orgs/{org}/tokens` · `DELETE …/tokens/{token_id}` | Runner API tokens: list (prefix only), create (secret shown once, `Cache-Control: no-store`), revoke (built in 6.3) | admin |

## Runner protocol
| Method & path | Purpose |
|---|---|
| `POST /v1/runner/runs` | (self-hosted, org API token) register a run: repo, SHA, branch, trigger, PR → the booting run + its run token (`Cache-Control: no-store`). Built in 6.3 |
| `GET /v1/runner/runs/{run}/config` | The run, its clone URL with a **clone token** (GitHub installation token narrowed to this one repository, `contents: read`), and secrets (`Cache-Control: no-store`; never logged). A run from a fork gets no secrets. Built in 3.6; secrets in 5.7: all of the repository's, of which the runner uses only the ones `august.yml` names |
| `POST /v1/runner/runs/{run}/events` | Phase updates, ≤ 100 per batch. The boot phase passing moves the run booting → testing. The runner sends each phase when it starts and when it ends, and every phase's last status again before the results, so a lost update costs nothing but the live view. Built in 3.6, live since 5.8 |
| `POST /v1/runner/runs/{run}/artifacts` · `POST …/artifacts/{id}/complete` | Request presigned PUT URLs for a batch of artifacts (≤ 100), then confirm each upload (`internal/artifact`, 2.7). A runner completes only its own run's artifacts. Built in 3.6 |
| `POST /v1/runner/runs/{run}/results` | Final normalized results ([test-phases](test-phases.md#normalized-result-shared-schema-in-apiopenapiyaml)), sent once; evidence must be the run's own artifacts. A blocker ends a booting run as **blocked**. Otherwise the run moves to **triaging** (the response's status), keeping `fail_on` (default `high`); the `run.triage` job concludes it ([triage rules](test-phases.md#triage-rules)). Findings are kept one per fingerprint; a finding may carry `reproduction` (the runner's replays). Built in 3.6 (`internal/results`); triage in 4.8 |
| `GET /v1/runner/runs/{run}/flows` · `POST …/flow-drafts` · `POST …/flow-versions/{version}/healed` · `POST …/flow-runs` | The repository's approved flows to replay; save explored drafts; save a healed version; record a flow run step by step (a replay, or in mode `explore` how a draft went while it was explored, on the version saving it returned). Built in 4.4, see [flows](#flows-built-in-44) |
| `POST /v1/runner/runs/{run}/llm/v1/messages` | The LLM gateway: Anthropic's Messages API, budget-checked and cost-logged, with `X-August-Purpose`. Built in 4.1; see below |

### Run tokens and retries (built in 3.6)
- **Minting:** the orchestrate job mints a token just before it launches the sandbox. Only its SHA-256 is stored, one per run; a relaunch replaces it, so the old one stops working. It lasts `AUGUST_RUN_TIMEOUT` + 10 minutes.
- **Random, not signed:** a lookup per request is cheap, a token can be revoked by deleting its row, and there is no signing key to manage or rotate.
- **Checks, in order** (`runnerAuth`, at the HTTP level before the generated router):
  1. The bearer must be an unexpired run token.
  2. The path's run must be the token's run; another run's path answers 404.
  3. A repeated `Idempotency-Key` replays the first response (`Idempotent-Replayed: true`), even once the run has finished. The same key with a different body (or path) gets 422.
  4. The run must be booting or testing (409 otherwise).
- **Replies kept:** every non-5xx response to a keyed POST is stored per run for 7 days. A 5xx is not stored, so a retry runs again. Two concurrent requests with one key both run; the runner sends a key's retries one at a time.
- A session cookie never opens these endpoints, and the guard refuses a run-token operation that `runnerAuth` did not authenticate.

### Org API tokens and self-hosted runs (built in 6.3)
- **Tokens:** an admin creates one per CI system in the dashboard (`manage_tokens`). The secret is `aug_` + 43 base64url characters (256 random bits), returned once with `Cache-Control: no-store`; only its SHA-256 is stored, with the first 12 characters to tell tokens apart (`internal/selfhosted`). One scope, `runner`: the token can only register runs. At most 50 unrevoked per org. Revoking stops it at once; run tokens it already obtained work until their run ends. `last_used_at` shows whether a token is still in use. Tokens belong to the org, not to their creator.
- **Checks** (the guard, for `security: [orgToken]` operations): a per-IP limit (300 per 10 minutes; CI runners of many customers share addresses), then the bearer must be an unrevoked token with the `aug_` shape. Then a per-token limit of 60 registrations per 10 minutes. 401 for a wrong token, 404 for a repository not connected to the token's org (the same answer whether it exists elsewhere or not), 409 when the repository's runs are off, 422 for fields that don't fit together.
- **Registration:** the run is inserted with `mode = selfhosted` and moved straight to **booting** (no orchestrate job: the runner is already running), superseding the PR's older runs like any run. Its run token is minted as for a cloud run and lasts `AUGUST_RUN_TIMEOUT` + 10 minutes. From there the runner protocol is the cloud runner's, unchanged: the dashboard, the Check and the PR comment work the same way.
- **What a self-hosted run does not get:** a clone token (the runner has the checkout), secrets (they are the customer's, on their runner) and the LLM gateway (their own key).
- **Client** (`runner/upload`, Apache-2.0): `Register`, then `Session.Send(result.Run)`: the run's files and flow screenshots as artifacts (prepare → PUT → complete, in batches of 100), its phases, then its findings with their evidence's artifact IDs. Every keyed POST is retried with the same `Idempotency-Key` on a lost connection, 429 or 5xx (honouring `Retry-After`, up to 4 attempts); registration has no key, so it is retried only on 429, 502, 503 and 504. A 504 after the API did register leaves an extra booting run: the reaper times it out, and for a PR the retry's run supersedes it. Presigned PUTs never carry the token.
- **CLI:** `august run` reads `AUGUST_TOKEN` and `AUGUST_API_URL` (no default URL, so a token only goes where its owner points it; `https://`, or `http://` to localhost). A malformed token or URL is a usage error (exit 2) before anything is sent, and errors never repeat the token. With or without a token the run writes `august-report/index.html` (`runner/htmlreport`): one self-contained file, no script, a CSP that blocks every load, screenshots inlined within a size budget, all app-derived text escaped.

### LLM gateway (built in 4.1)
- **Shape:** the route is Anthropic's Messages API under the run, so the agent points Anthropic's SDK at `<api>/v1/runner/runs/{run}/llm` with the run token as its auth token, and the SDK adds `/v1/messages`. `runnerAuth` checks the token like any runner call. It is operation `llmMessages` in the contract but a plain handler (`internal/api/llm.go`), so the body reaches the provider byte for byte; a test keeps the handler's path and header in step with the contract.
- **Purpose:** `X-August-Purpose` (`LLMPurpose`: explore, heal, judge, triage) labels the cost. `RunnerConfig.llm_models` gives the agent the model for each purpose. By default they are Claude (`runner/llm.PurposeModels`: judge → Haiku 5.5, explore and heal → Sonnet 5.5, triage → Opus 5.5).
- **Provider:** `AUGUST_LLM_*` picks another provider, models and prices ([ADR-0012](../decisions/0012-model-providers.md), [variables](../../runner/README.md#ai-models)). Each serves the Messages API, so requests are not translated.
- **An org's own provider (built in 4.10):** `internal/models` stores one per org, and every call for that org goes there: its runs, triage and setup proposals. If it fails, the call fails; August's default never steps in, because the org chose where its data goes. The run budget holds for both. Its address must be public `https` (any address when `AUGUST_ENV=local`), and changing it means entering the key again.
- **Policy** (`runner/llm.Provider.Check`): only the models chosen for a purpose; `max_tokens` 1–32,000; no streaming; only the agent's own tools, so no server tools (web search, code execution), MCP servers or containers, which would run outside the sandbox's egress allowlist. Bodies up to 20 MiB, for screenshots.
- **Budget:** a run may spend `AUGUST_LLM_RUN_BUDGET_USD` (default 5). The gateway checks `runs.cost_usd` before forwarding and answers 403 once it is spent. Calls in flight together can each overshoot by their own cost.
- **Accounting:** each call adds a row to `llm_calls` (tokens by kind, cost, latency) and its cost to `runs.cost_usd`, in one statement. Cost uses the user's price, else the table in `runner/llm/prices.go` (checked against Anthropic's and DeepSeek's pricing pages), else what OpenRouter reports; Haiku 5.5 prompts over 100,000 tokens use its higher prices.
- **Errors:** the provider's own errors pass through with their status, except a refused key (401/403), which becomes 502: the gateway's key is wrong, not the run's token. No provider configured: 503.
- **In-process (built in 4.8):** the triage job asks through `gateway.Service.AskForRun` with purpose `triage`, under the same policy, budget and accounting as the route.
- **Self-hosted (phase 6):** the gateway refuses a self-hosted run (403, built in 6.3): August's key is never spent on it. The runner will serve the same route from `runner/llm` with the customer's key and an in-memory budget, so the agent has one code path.

### Run events (built in 5.4)
- **What it sends:** a `run` event (`{status, finished}`) on connecting and whenever the run, its phases, flow runs or findings change. It says *that* something changed; the page reads the run again through the normal endpoints, so there is one shape for each resource and nothing to merge in the browser.
- **How it notices:** each open stream asks Postgres once a second for `GetRunVersion`, a hash of what the page shows, and sends it as the event `id`. A reconnect sends it back as `Last-Event-ID` and hears nothing twice. Polling works with any number of API processes and needs no listener connection; if open streams ever load the database, `LISTEN/NOTIFY` can replace the ticker without changing the contract.
- **How it ends:** when the run finishes (`finished: true`), after 5 minutes (the browser reconnects, which checks session and membership again), or when the server shuts down (`httpx.Draining`), so an open tab never holds up a deploy. At most 1000 streams per process, then 503.
- **Timeouts:** the handler lifts the server's read deadline, which would cancel the request, and gives each write 10 s instead of the server's 60 s for the whole response. A comment every 15 s keeps proxies from closing a quiet stream.

### Setup proposals (built in 5.3)
- **Flow** (`internal/setup`): `POST …/setup` stores a pending row and enqueues `repo.setup`; the dashboard polls `GET …/setup` until it is `ready` or `failed`. A job because reading GitHub and asking the model takes longer than a request may. One proposal per repository; starting over replaces it, and the older job's result is dropped.
- **Reading the repository:** `github.Files` is an `fs.FS` over GitHub's git API at the default branch's head, with a token that can only read that one repository. It fetches a directory or file when first asked, at most 100 calls and 1 MiB per file. The runner's own `detect` and `config` packages run on it unchanged. No repository code runs.
- **Refining:** Claude (purpose `setup`, mid tier) sees the root's file names, a fixed list of manifests, up to three workflows and what detection found. A real `.env` is never sent, and sample ones only as variable names. Its answer must pass the runner's own `august.yml` parser and is written out again from the parsed values. Without a key, or when the call or answer is no good, the proposal is detection's (`source: detection`).
- **Limits:** 10 proposals per hour per org. The cost is logged in `llm_calls` against the repository, since there is no run.
- **Nothing is written to GitHub** ([ADR-0007](../decisions/0007-ai-suggests-never-commits.md)); a person adds the file.

### Dry runs (built in 5.8)
- **What it is:** a cloud run at the proposal's commit that carries its own `august.yml` (`runs.dry_run_config`, `RunnerConfig.dry_run_config`) and stops once the app is healthy. No tests, flows or scans, so no model calls. It works before runs are switched on for the repository, and gets the repository's secrets like any run.
- **Only a person starts one,** naming the proposal they have read: `setup.DryRun` refuses any other. No job and no model reply reaches it, because the file may hold commands the model wrote ([rule](../rules/coding/ai-safety.md)). One at a time per proposal.
- **Where it doesn't show:** GitHub (no Check Run, and "Re-run" ignores it), the findings inbox and the trends. It is in the runs list, marked as a dry run.
- **Progress:** the runner reports each boot step (build, services, setup, start, health) as the boot phase's `step`; every run does. Logs are not streamed: a failed step's log comes with its blocker.

### Flows (built in 4.4)
Storage rules are in [data-model](data-model.md#flows-built-in-44); the agent side is in [test-agent](test-agent.md).
- **Steps are checked against the contract.** The generated server does not check lengths, item counts, enums or `oneOf`, so the flow handlers check each body against its schema in the embedded spec (`conform` in `internal/api/flows.go`): a step outside the closed `Step` set, an extra property, more than 100 steps or 8 drafts gets 422. Stored steps are replayed in later runs, so nothing else gets in.
- **Runner scope.** A runner sees and heals only its own repository's flows (another repository's or org's version: 404), and a flow run's screenshots must be its own run's artifacts (422). Drafts and healed versions with the steps of a live version return that version, so a retry without a key stores nothing twice; flow runs need the `Idempotency-Key` for safe retries.
- **Approval** needs the `triage` capability (member and up, [roles](../04-frontend/auth-and-rbac.md)). Approving retires the flow's approved version; approving the approved version again changes nothing; a retired version cannot be approved (409). Replay (`GET …/flows`) returns only approved versions, so a draft or healed version runs only after a person approves it.
- **Export** serves the version's script as `<slug>.v<version>.spec.ts`, `text/plain` with `nosniff`, as an attachment: it is never rendered.
- **Recordings (5.5).** A flow run report may carry `artifacts` (≤ 10 IDs): the video, trace, HAR and console log of the whole flow, which must be the run's own uploads. The runner fills them in from the files it uploaded; IDs in the agent's output are ignored.
- **Coverage (4.5).** `ReplayFlow` and `FlowVersion` carry `coverage_files` (repository paths, `[]` until measured), which impact mode selects flows by. A flow run report may carry `coverage_files` (≤ 20,000 paths of ≤ 1,024 characters); a passed replay's become the version's coverage ([data-model](data-model.md#flows-built-in-44)).

### Artifact storage (built in 2.7)
- **Keys are IDs only:** `orgs/<org>/runs/<run>/<artifact>`. A file name is stored as data and sent back in `Content-Disposition`; it never reaches a storage path.
- **Per-kind rules** (`internal/artifact`): each kind allows a fixed set of content types and a size cap (screenshot 20 MiB, video 500 MiB, trace 200 MiB, others 50–100 MiB). A test keeps the rules in step with the `artifact_kind` enum.
- **The upload signature pins size and type**, so storage refuses any other body. The runner reports the SHA-256; the API records it but cannot recompute it without reading the object.
- **Two steps:** a row is created when the upload is prepared, and it is listed or served only after `complete` finds an object of the declared size and type (`uploaded_at`).
- **Downloads:** screenshots and videos are served `inline`; every other kind, HTML reports included, is an `attachment` and is served with the stored content type forced by the signature. Storage content never renders as a page on the storage origin.
- **Config:** `AUGUST_S3_BUCKET` (required), `AUGUST_S3_REGION` (default `us-east-1`), `AUGUST_S3_ENDPOINT` (path-style, for SeaweedFS or another S3-compatible store), `AUGUST_S3_PUBLIC_ENDPOINT` (the host in presigned URLs when browsers and sandboxes reach storage by another name), keys as a pair or neither (then the AWS default credential chain). The API logs a warning at startup when the bucket is unreachable and keeps serving.

## Conventions
Cursor pagination (`?cursor=&limit=`) · `Idempotency-Key` header on POSTs from runners · timestamps in RFC 3339 UTC · resource IDs are UUIDv7 strings · rate limits per token and per IP (`429` + `Retry-After`; built for `/v1/auth/` in 2.9, see [auth](../04-frontend/auth-and-rbac.md#sign-up-and-sign-in)).
