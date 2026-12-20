# Auth and RBAC

> **TL;DR:**
> - The Go API owns auth: GitHub OAuth and an email magic link.
> - It sets an HttpOnly session cookie on the dashboard origin through the `/api` rewrite.
> - Users belong to orgs with one role each: **Owner, Admin, Member, Viewer**. Permissions are checked in the API (authoritative) and mirrored in the UI.

## Sign-up and sign-in
Built in checklist 2.3: `backend/internal/auth`, endpoints in [api.md](../03-architecture/api.md#auth-endpoints).

1. `/signup` or `/login` → **Continue with GitHub** or **email magic link**.
   - **GitHub:** OAuth with PKCE, using the August GitHub App's client credentials ([one App for sign-in and repos](../03-architecture/github-integration.md#app-permissions-minimum)). An OAuth app also works for sign-in only (`read:user`, `user:email`). The state and verifier live in a 10-minute `__Host-august_oauth` cookie. Only the account's **verified primary** email is used. A GitHub account is matched by its GitHub ID first, then by email, which links it to an existing email user. `return_to` must be a local path; anything else becomes `/`.
   - **Magic link:** 15 minutes, single use, token stored hashed. The request always answers 202, so it doesn't reveal whether an account exists. The email links to `/auth/verify#token=…`. The token sits in the URL **fragment**, so it never reaches a server log or a Referer. The page then POSTs it to `/v1/auth/magic-link/verify`, so mail scanners that prefetch links can't use it up.
2. First login creates the user. If they have a pending invite, accept it; otherwise go to **create org** (invites and org creation: checklist 5.2).

### Dashboard pages (built in 5.2, `apps/web/src/app/(auth)`, `(app)`)
- `/login` and `/signup` are the same two flows with different wording. "Continue with GitHub" shows only when `GET /v1/features` says GitHub sign-in is configured; otherwise the email form is the primary button. `?return_to=` is kept (`safeReturnTo`, the same rule as the API) and `?error=github` from the API's callback shows a message.
- The magic-link form remembers `return_to` in localStorage for 20 minutes, because the email usually opens in a new tab. `/auth/verify` reads `#token=…`, removes it from the address bar, POSTs it once (guarded against React's double effects) and goes to the remembered page, else `/app`.
- `/app` opens the user's first org, or `/orgs/new` when they have none. `/orgs/new` suggests a slug from the name until the slug is edited by hand.
- `/invites/accept` keeps `#token=…` in localStorage, checks `GET /v1/me`, and when signed out sends the visitor to `/login?return_to=/invites/accept`. Signed in, it shows the account's email and an **Accept** button (plus sign out, for the wrong account); success opens the org.
- A server page without a session redirects to `/login?return_to=…` (the org, under `/[org]`). An unknown org and an org the user doesn't belong to render the same not-found page.
- The browser reaches the API same-origin through the `/api` rewrite (`apps/web/src/config/api.ts`; `AUGUST_API_URL` must be set at build time). Server components call the API directly and forward the session cookie; they only read. Every mutation goes through the browser client with the CSRF token from `GET /v1/me`.
- `invites` is a reserved org slug, like the other top-level routes.
3. Session: an opaque token in a `__Host-august_session` cookie (HttpOnly, Secure, SameSite=Lax, Path=/), stored as a SHA-256 hash. 30-day sliding expiry, renewed at most hourly. Revocable from **Settings → Sessions** (`GET /v1/me/sessions`, `DELETE /v1/me/sessions/{id}`).
4. CSRF has two layers:
   - Every mutating request that uses the session needs `X-CSRF-Token`. The token is an HMAC of the session token, so nothing extra is stored; the dashboard reads it from `GET /v1/me`.
   - Every mutating browser request must come from the dashboard origin (`Origin` / `Sec-Fetch-Site`). This also blocks login CSRF on the public auth endpoints.
5. Rate limits (built in 2.3 and 2.9), counted in Postgres (`rate_limits`) so every API replica shares them; a limited request gets `429` with `Retry-After`:
   - **Per client address:** 30 requests per 10 minutes over every `/v1/auth/` operation. IPv6 clients count per /64. The client address is the direct peer unless it is a trusted proxy (`AUGUST_TRUSTED_PROXIES`); then `X-Forwarded-For` is read right to left up to the first untrusted address, so a client cannot spoof it by sending the header itself.
   - **Per email address:** 5 sign-in links per 15 minutes, case-insensitive.
6. **The sign-in email is sent by the worker** (`auth.magic_link` job), so a slow mail server never holds a request. The worker creates the token, not the API: a token in the job's arguments would sit unhashed in the job table. A retried job makes a fresh token.
7. **Cleanup** (hourly `maintenance.cleanup`): expired sessions and sign-in tokens are deleted.

Which operations need a session is declared once, in `api/openapi.yaml` (`security: []` marks the public ones). The API reads it from the embedded spec.

**Later (enterprise):** SAML/OIDC SSO and SCIM through WorkOS or an equivalent, behind the same session model.

## Invites
Built in 2.10 (`internal/invite`). An admin invites an email address with a role (`POST /v1/orgs/{org}/invites`); only an owner may invite an owner (`rbac.CanAssign`). The worker's `org.invite_email` job creates the token (stored hashed only, never in job arguments) and emails `/invites/accept#token=…`, valid 7 days. Inviting an address with an open invite replaces it (a resend; only the newest link works). An address that already belongs to a member gets 409. Each org may send 50 invites a day. The dashboard page POSTs the token to `/v1/invites/accept`; the caller must be **signed in with the invited address**, so a forwarded link is useless. A member who accepts keeps their role. Admins list and revoke open invites; unaccepted invites are deleted 30 days after expiry.

## Roles and permissions
| Capability | Owner | Admin | Member | Viewer |
|---|---|---|---|---|
| View runs, findings, flows, trends, artifacts | ✅ | ✅ | ✅ | ✅ |
| Trigger, cancel or re-run runs | ✅ | ✅ | ✅ | ❌ |
| Triage findings (ack / not a bug), approve flows | ✅ | ✅ | ✅ | ❌ |
| Enable repos, edit config, manage secrets | ✅ | ✅ | ❌ | ❌ |
| Invite and remove members, change roles (not Owner) | ✅ | ✅ | ❌ | ❌ |
| Runner API tokens | ✅ | ✅ | ❌ | ❌ |
| Billing, plan, delete org, transfer ownership | ✅ | ❌ | ❌ | ❌ |

- One **Owner** minimum per org. Only an Owner can create another Owner, or demote or remove one.
- Enforcement (built in checklist 2.4):
  - **The table:** `backend/internal/rbac` holds the one permission table (source of truth). Its test mirrors the table above row by row.
  - **Each operation:** every operation under `/v1/orgs/{org}` declares the capability it needs in `api/openapi.yaml` (`x-august-capability`). The API refuses to start if an `{org}` operation has none, or names one `rbac` doesn't know.
  - **The guard:** API middleware loads the caller's membership for the slug in the path and checks the capability. Non-members get **404**, so the API never confirms an org exists. Members without the capability get **403**.
  - **Members and owners:** role changes and removals run in one transaction. It locks the actor, the target and every owner in a fixed order, re-checks the actor's role, and keeps at least one owner. Two owners demoting each other at the same moment can't leave the org ownerless; a test runs that race.
- The dashboard reads each org's `role` and `capabilities` from `GET /v1/me` and `GET /v1/orgs/{org}` to show or hide UI, never to enforce ([R2](../rules/workflow/dry.md)). `apps/web/src/lib/rbac.ts` holds `can(org, capability)` and the two owner rules (`assignableRoles`, `canManageRole`); the members page uses them to offer role pickers, Remove and Leave. A test keeps the OpenAPI `Capability` enum equal to `rbac.All()`.
