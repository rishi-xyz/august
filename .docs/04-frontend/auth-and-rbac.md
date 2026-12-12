# Auth and RBAC

> **TL;DR:**
> - The Go API owns auth: GitHub OAuth and an email magic link.
> - It sets an HttpOnly session cookie on the dashboard origin through the `/api` rewrite.
> - Users belong to orgs with one role each: **Owner, Admin, Member, Viewer**. Permissions are checked in the API (authoritative) and mirrored in the UI.

## Sign-up and sign-in
1. `/signup` or `/login` → **Continue with GitHub** (OAuth; `read:user`, `user:email`), or **email magic link** (15 min, single use, token stored hashed).
2. First login: create a user. If they have a pending invite, accept it; otherwise go to **create org**.
3. Session: an opaque token in a `__Host-august_session` cookie (HttpOnly, Secure, SameSite=Lax), with a 30-day sliding expiry, revocable from **Settings → Sessions**.
4. CSRF: double-submit token header on every mutating request.
5. Rate limits on `/auth/*`: per IP and per email.

**Later (enterprise):** SAML/OIDC SSO and SCIM through WorkOS or an equivalent, behind the same session model.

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

- One **Owner** minimum per org. Only an Owner can create another Owner.
- Enforcement: the API middleware loads the membership and checks the role against a single permission table in `backend/internal/rbac` (the source of truth). The web app reads the same capabilities from `GET /v1/me` to show or hide UI, never to enforce ([R2](../rules/workflow/dry.md)).
