# API

> **TL;DR:** REST + JSON under `/v1`, defined in `api/openapi.yaml`, from which the Go server stubs and the TS/Go clients are generated. The dashboard uses a session cookie; runners use bearer tokens. Errors use RFC 9457 problem+json.

## Auth
| Caller | Credential | Scope |
|---|---|---|
| Dashboard | `HttpOnly; Secure; SameSite=Lax` session cookie, plus a CSRF token on mutations | User's memberships + role ([RBAC](../04-frontend/auth-and-rbac.md)) |
| Cloud runner | **Run token**: signed, one run, expires at TTL | Only that run's runner endpoints |
| Self-hosted runner | **Org API token** (`aug_…`, stored hashed) | Create runs and upload results for that org's repos |
| GitHub | HMAC-SHA256 webhook signature | `POST /v1/github/webhook` only |

## Auth endpoints
| Method & path | Purpose |
|---|---|
| `POST /v1/auth/magic-link` | Email a sign-in link (always 202; 429 past 5 per 15 min per address) |
| `POST /v1/auth/magic-link/verify` | Exchange the link's token for the session cookie |
| `GET /v1/auth/github/start` · `GET /v1/auth/github/callback` | GitHub OAuth (PKCE); the callback always redirects to the dashboard |
| `POST /v1/auth/logout` | End the session |
| `GET /v1/me/sessions` · `DELETE /v1/me/sessions/{id}` | List and revoke own sessions |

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
| `POST /v1/orgs/{org}/invites` · `POST /v1/invites/{token}/accept` | Invites | admin |
| `GET /v1/orgs/{org}/repos` · `PATCH …/repos/{repo_id}` | List connected repos; turn runs on or off | viewer / admin |
| `POST …/repos/{repo}/detect` | Detect stack + AI-proposed `august.yml` | admin |
| `GET/PUT/DELETE …/repos/{repo}/secrets/{name}` | Secrets (values write-only) | admin |
| `GET …/runs` · `GET …/runs/{run}` · `POST …/runs/{run}/cancel` · `POST …/repos/{repo}/runs` | Runs (built in 2.6): keyset-paged list (`before`, `limit` ≤ 100, `next_before`); a manual run starts at a branch's head, read through the App | viewer / member |
| `GET …/runs/{run}/events` | Server-Sent Events: live phase updates (with phase events, 3.x / 5.4) | viewer |
| `GET …/runs/{run}/findings` · `PATCH …/findings/{id}` | Findings; triage status | viewer / member |
| `GET …/flows` · `POST …/flows/{flow}/versions/{v}/approve` · `GET …/export` | Flows; approve; export Playwright | viewer / member |
| `GET …/artifacts/{id}` | 302 to a presigned URL | viewer |
| `GET …/metrics` | Trends: pass rate, flake rate, duration, cost | viewer |
| `GET/POST/DELETE /v1/orgs/{org}/tokens` | Runner API tokens | admin |

## Runner protocol
| Method & path | Purpose |
|---|---|
| `POST /v1/runner/runs` | (self-hosted) register a run: repo, SHA, PR → returns run ID + run token |
| `GET /v1/runner/runs/{run}/config` | Resolved config + secrets (cloud mode; fetched once over TLS, never logged) |
| `POST /v1/runner/runs/{run}/events` | Phase started / finished, progress (batched) |
| `POST /v1/runner/runs/{run}/artifacts` | Request presigned PUT URLs for a batch of artifacts |
| `POST /v1/runner/runs/{run}/results` | Final normalized results ([test-phases](test-phases.md#normalized-result-shared-schema-in-apiopenapiyaml)) |
| `POST /v1/runner/llm/messages` | (cloud) LLM proxy: budget-checked, cost-logged |

## Conventions
Cursor pagination (`?cursor=&limit=`) · `Idempotency-Key` header on POSTs from runners · timestamps in RFC 3339 UTC · resource IDs are UUIDv7 strings · rate limits per token and per IP (`429` + `Retry-After`).
