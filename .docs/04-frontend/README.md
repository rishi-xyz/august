# 04 · Frontend

> **TL;DR:**
> - One Next.js app (`apps/web`) with two route groups: `(marketing)` (landing, pricing, docs links) and `(app)` (the authenticated dashboard).
> - Stack: TypeScript strict, Tailwind, shadcn/ui (Radix), TanStack Query, and a typed API client generated from OpenAPI.
> - The Go API is reached through a same-origin `/api` rewrite.

| Doc | What it answers |
|---|---|
| [landing.md](landing.md) | Marketing site structure and copy sources |
| [auth-and-rbac.md](auth-and-rbac.md) | Sign-up and sign-in, sessions, org roles, and the permission matrix |
| [dashboard.md](dashboard.md) | Page-by-page spec of the app: runs, run detail, flow viewer, findings, trends, settings |
| [design-system.md](design-system.md) | Tokens, components, charts, accessibility, states |

Rules: [typescript.md](../rules/coding/typescript.md).
