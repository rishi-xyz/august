---
session: auth-pages (parallel agent worktree, checklist 5.2)
date: 2026-12-17
status: done
---

# 2026-12-17 — Auth pages, org creation, invites, roles (checklist 5.2)

## Summary
Built the dashboard's sign-in pages (`/login`, `/signup`, `/auth/verify`, `/invites/accept`), org creation (`/orgs/new`, `/app` landing) and the dashboard shell every later page builds on: top bar with org switcher and user menu, sidebar from config, session context, typed API client, settings (General, Members with invites and roles, Sessions). Added `GET /v1/features` so the sign-in page hides GitHub when it isn't configured. Taken over from an agent that was cut off; finished, rebased twice and checked end to end against a throwaway stack (Postgres, Mailpit, API, worker, production build) with a Playwright click-through: sign up by email, create an org, rename it, invite as admin, accept as the invitee (signed out first), demote to viewer, sign out.

## Decisions
- **Same-origin `/api` rewrite for the browser; server components call the API directly and only read**: the session cookie stays first party and the API's Origin check sees the dashboard. Mutations go through the browser client with the CSRF token, never through server actions.
- **One typed client over the generated OpenAPI `paths`** (`lib/api/client.ts`, `types.ts`) instead of adding openapi-fetch: a small file, no new dependency, every path, body and response checked at compile time.
- **`GET /v1/features` (public, outside `/v1/auth/`)**: the sign-in page must know whether GitHub sign-in works without spending the per-address auth rate limit. An unreachable API counts as "no optional features", so email sign-in still shows.
- **localStorage handoff for `return_to` and the invite token**, 20-minute expiry, read once: the sign-in email usually opens in a new tab, so in-memory state is gone; the token never goes into a URL query or a server log.
- **Signed-out invitees sign in first, then accept with a button** (no auto-accept): the API only accepts from the invited address, and showing "signed in as …" with sign out handles the wrong-account case.
- **Placeholder `[org]/[section]` page for sidebar entries without a page**: a new org lands on Runs, which 5.4 builds. Static section folders take precedence, so later work needs no change here; anything not in `orgNav` stays a 404.
- **Pages read `params` and fetch only inside `<Suspense>`**: with Cache Components and Partial Prefetching, Next 16.5 flags reads outside Suspense as blocking instant navigation (seen in `next dev`). Each page wraps an async child in a layout-shaped skeleton.
- **A 401 under `/[org]` returns to the org after sign-in** (`getMe(orgPath(slug))`): a server component can't see the full path; the org is the useful approximation.
- **Plain Tailwind UI primitives (native `<dialog>`, native popover with CSS anchor positioning) instead of shadcn/Radix for now**: what 5.2 needs works without new dependencies; design-system.md lists what exists.
- **`invites` added to reserved org slugs**: `/invites/accept` is a top-level route.
- **Removed the unused `hasSessionCookie` helper**: a cookie check alone would loop on an expired cookie (`/login` → `/app` → 401 → `/login`).

## Files changed
- `api/openapi.yaml`, `backend/internal/api/server.go`, `server_test.go`, generated code: `GET /v1/features`.
- `backend/internal/org/org.go`, `org_test.go`: `invites` is reserved.
- `packages/shared/src/index.ts`: `Me`, `Org`, `Member`, `Invite`, `Session`, `Features`, … type aliases.
- `apps/web/src/app/(auth)/*`, `(app)/*`, `not-found.tsx`: pages.
- `apps/web/src/components/{app,auth,orgs,settings,ui}/*`, `status-pill.tsx`: shell, forms, tables, primitives.
- `apps/web/src/config/{api,nav,routes}.ts`, `src/lib/*`: API client, errors, rbac mirror, return-to, handoff, formatting.
- `apps/web/next.config.ts`, `package.json`, `globals.css`; marketing components now import shared `ui/` pieces.
- `.docs/03-architecture/api.md`, `.docs/04-frontend/{auth-and-rbac,dashboard,design-system}.md`, `.docs/checklist.md`.

## Errors hit
- `net::ERR_NETWORK_CHANGED` in the local Playwright smoke run (other agents' Docker networks): with `next dev`, a form submitted before its chunks loaded fell back to a native GET. Switched the smoke run to the production build and waited for network idle; passed. Known flake, fixed elsewhere.
- Lint errors in the inherited `client.test.ts` (non-null assertions, base-to-string, void in expression) fixed.

## Open questions
- Should a signed-in visitor to `/login` be sent straight to `/app`? Not done: it costs a `GET /v1/me` on every sign-in page view. Owner.
- Leaving an org as its last owner is offered and refused by the API with its message; hiding it needs the owner count on the members list. Owner/UX.

## Next steps
- 5.3–5.7 add pages under `src/app/(app)/[org]/<section>/` and entries in `src/config/nav.ts`; delete `[org]/[section]` when every section exists.
- Dashboard E2E tests with axe (design-system.md) once there is a harness for the web app.
