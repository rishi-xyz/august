---
session: landing-page (parallel agent worktree, checklist 5.1)
date: 2026-12-17
status: done
---

# 2026-12-17 — Landing page (checklist 5.1)

## Summary
Built `/` in `apps/web`: hero with a sample PR report, how it works plus the suggest-only promise, value blocks, self-hosted section, pricing teaser, FAQ, closing CTA, header and footer. All copy in `src/content/marketing.ts`. Added Vitest to the web app with a server-render test of the page. Checked screenshots at 390, 820 and 1440 px, light and dark.

## Decisions
- **Hero option 3 ("QA for every commit. No staging required. Code never leaves.")**: landing.md already chose it for the MVP; the positioning line ("The PR check that runs your real app…") closes the page instead.
- **The hero visual is an HTML mock of the PR check and comment, not a screenshot**: it is the most characteristic thing in the product's world, shows the safety principle in place ("Suggested fix. Nothing was pushed"), stays crisp in both themes and costs no image bytes. It is labelled as an example so nobody reads it as a real customer result.
- **Headline set as three passing checks**: the same visual language as the report beside it; the one typographic risk on the page. Everything else stays quiet (definition lists, plain bands).
- **One animation only** (report rows arriving in sequence, `animate-check-in`), off under `prefers-reduced-motion`. The LCP element (the `h1`) is never animated.
- **Design tokens kept** (Inter, JetBrains Mono, indigo primary, status colors from `globals.css`); added the `--card` token the design system already lists.
- **No analytics script**: the task forbids tracking scripts and the provider is not chosen; noted in landing.md as an owner decision.
- **Links**: CTAs point at `/signup` and `/login` (5.2 builds them; until then the prefetch gets 404). `/pricing`, `/security`, `/open-source` don't exist, so nav and secondary CTA use in-page anchors.
- **Section copy (id, title, intro) lives in `sections` in the content module**, and `Section` takes it whole, so ids, nav anchors and headings cannot drift apart (R2).
- **Header hides its sign-up button below `sm`**: at 390 px the wordmark, Sign in and the CTA overflowed; the hero's own CTA is the first thing on screen there.
- **Vitest in the web app** (`vitest: catalog:`, no new version) with `resolve.tsconfigPaths` and `renderToStaticMarkup` in a Node environment: no jsdom or testing-library dependencies needed for static server components. Section anchors are listed literally in the test (E-012).
- **Pricing teaser** restates only what pricing.md states (Free: 10 cloud runs, 10 AI credits, 1 repo, 3 seats; Team $299/mo annual; Enterprise from about $25K/yr).

## Files changed
- `apps/web/src/content/marketing.ts`: all landing copy and data.
- `apps/web/src/app/(marketing)/layout.tsx`, `page.tsx`, `page.test.tsx`: shell, page, test.
- `apps/web/src/components/marketing/*`: sections, header, footer, icons, PR report mock.
- `apps/web/src/components/ui/button-link.tsx`, `styles.ts`: button styles and focus ring.
- `apps/web/src/app/globals.css`: `--card`, `animate-check-in`, smooth scrolling.
- `apps/web/package.json`, `vitest.config.mts`, `pnpm-lock.yaml`: Vitest.
- `.docs/04-frontend/landing.md`, `design-system.md`: what was built.

## Errors hit
- [E-013](../errors.md): the first commit attempt from this worktree let the pre-commit tests' git commands act on the real repository (stray commits, emptied index, `core.bare = true` in the shared config). Repaired, and the pre-commit hook now unsets git's local env vars.
- Mobile overflow found from screenshots and fixed: grid items need `min-w-0` around a wide `pre`.

## Open questions
- Analytics provider (Plausible hosted, self-hosted, or none): owner.
- Product name, the Action's name (`august-dev/action` is a placeholder) and a contact route for Enterprise: owner.
- `StatusPill` / status icons: the dashboard (5.4) will build the shared status component; the landing mock's two icons should move onto it then.

## Next steps
- `/pricing`, `/security` and `/open-source` pages (reuse `pricing`, `selfHosted` from the content module).
- Swap in-page anchors for those routes once they exist.
