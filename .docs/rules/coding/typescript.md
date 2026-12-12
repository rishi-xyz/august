# TypeScript, Next.js and Tailwind rules (dashboard, landing page, test agent)

> **TL;DR:** strict types, no `any`, zod at every boundary, Server Components by default, Prettier and ESLint with zero warnings.

- **Type check:** `tsc --noEmit` with `strict`, `noUncheckedIndexedAccess` and `exactOptionalPropertyTypes`.
- **Lint:** ESLint flat config with `typescript-eslint` `strictTypeChecked`, `eslint-plugin-jsdoc` (docs required on exports), `jsx-a11y`.
- **Format:** Prettier with `prettier-plugin-tailwindcss`.
- **Types:**
  - No `any`. Use `unknown`, then validate with `zod` at every boundary: API responses, env, config, LLM output.
  - API types are generated from OpenAPI, never hand-written ([R2](../workflow/dry.md)).
- **Errors:** typed results at boundaries. Never swallow an error in `catch`. User-facing error messages are mapped in one place.
- **Logging (Node):** `pino`, structured.
- **Naming:** `camelCase` functions, `PascalCase` components and types, `kebab-case` file names.
- **Next.js:**
  - Server Components by default; add `"use client"` only when needed.
  - All data fetching goes through one typed API client.
  - No business logic in components.
- **Tailwind:** a repeated class group becomes a component or a `cva` variant. No arbitrary values when a design token exists.
