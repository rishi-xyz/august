# API

> **TL;DR:** REST + JSON under `/v1`, defined in `api/openapi.yaml`, from which the Go server stubs and the TS/Go clients are generated. The dashboard uses a session cookie; runners use bearer tokens. Errors use RFC 9457 problem+json.

## Auth
| Caller | Credential | Scope |
|---|---|---|
| Dashboard | `HttpOnly; Secure; SameSite=Lax` session cookie, plus a CSRF token on mutations | User's memberships + role ([RBAC](../04-frontend/auth-and-rbac.md)) |
| Cloud runner | **Run token**: signed, one run, expires at TTL | Only that run's runner endpoints |
| Self-hosted runner | **Org API token** (`aug_…`, stored hashed) | Create runs and upload results for that org's repos |
| GitHub | HMAC-SHA256 webhook signature | `/webhooks/github` only |

## Resources (dashboard)
| Method & path | Purpose | Min role |
|---|---|---|
| `GET /v1/me` | Current user + orgs | any |
| `POST /v1/orgs` · `GET/PATCH /v1/orgs/{org}` | Create / read / update an org | owner for PATCH |
| `GET/POST /v1/orgs/{org}/members` · `PATCH/DELETE …/members/{user}` | Members and roles | admin |
| `POST /v1/orgs/{org}/invites` · `POST /v1/invites/{token}/accept` | Invites | admin |
| `GET /v1/orgs/{org}/repos` · `PATCH …/repos/{repo}` | List; enable or disable | member / admin |
| `POST …/repos/{repo}/detect` | Detect stack + AI-proposed `august.yml` | admin |
| `GET/PUT/DELETE …/repos/{repo}/secrets/{name}` | Secrets (values write-only) | admin |
| `GET …/runs` · `GET …/runs/{run}` · `POST …/runs/{run}/cancel` · `POST …/repos/{repo}/runs` | Runs | viewer / member |
| `GET …/runs/{run}/events` | Server-Sent Events: live phase updates | viewer |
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
