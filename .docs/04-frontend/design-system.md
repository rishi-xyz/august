# Design system

> **TL;DR:**
> - Tailwind with semantic CSS-variable tokens; light and dark themes.
> - shadcn/ui (Radix) components, copied into `src/components/ui` and owned by us.
> - Recharts for charts, one status color scale everywhere, and WCAG 2.2 AA.

## Tokens (CSS variables, mapped in `tailwind.config`)
| Group | Tokens |
|---|---|
| Surface | `--background`, `--foreground`, `--card`, `--muted`, `--border`, `--ring` |
| Brand | `--primary`, `--primary-foreground`, `--accent` |
| **Status** (used by pills, waterfall bars, charts, icons) | `--status-passed`, `--status-failed`, `--status-blocked`, `--status-flaky`, `--status-running`, `--status-queued`, `--status-canceled` |
| **Severity** | `--sev-critical`, `--sev-high`, `--sev-medium`, `--sev-low`, `--sev-info` |
| Radius / spacing | `--radius`; Tailwind spacing scale only (no arbitrary values) |
| Type | Inter (UI), JetBrains Mono (SHAs, logs, code) |

Built so far (`src/app/globals.css`): surface (`--card` included), `--primary`, status and severity tokens, light and dark through `prefers-color-scheme`, fonts through `next/font` (self-hosted at build time), and one animation, `animate-check-in`. Shared styles: `buttonClassName` (`src/components/ui/button.tsx`, used by `Button` and `ButtonLink`) and `focusRing` (`src/components/ui/styles.ts`).

Built in 5.2 (`src/components/ui/`, plain Tailwind, no shadcn/Radix yet): `Button` (with `pending`), `ButtonLink`, `Field` / `Input` / `Select`, `Alert` (with request ID), `Badge` (status tones), `Table` / `Th` / `Td`, `ConfirmDialog` (native `<dialog>`), `PopoverPanel` (native popover with CSS anchor positioning), `PageHeader` / `Panel`, `EmptyState` / `ErrorState` / `Skeleton`, `SkipLink`, `Wordmark` and the icon set (`icons.tsx`). `StatusPill` (`src/components/status-pill.tsx`) maps every run status to a label, tone and icon.

Status and severity colors are defined **once** and consumed through `statusVariants` / `severityVariants` (`cva`) ([R2](../rules/workflow/dry.md)). Color is never the only signal: always pair it with an icon and a label.

## Components
- **Base (shadcn/ui):** Button, Input, Select, Dialog, Sheet, DropdownMenu, Tabs, Table, Tooltip, Toast, Skeleton, Badge.
- **Product components** (`src/components/`): `StatusPill`, `SeverityBadge`, `PhaseWaterfall`, `StepList`, `ScreenshotViewer`, `VideoPlayer`, `TraceViewerFrame`, `LogPanel`, `FindingCard`, `CodeDiff`, `TrendChart`, `EmptyState`, `ErrorState`.
- Every product component has a story or test fixture, and a doc comment (feeds the [code index](../rules/workflow/code-index.md)).

## Charts
Recharts through one `TrendChart` wrapper (axes, tooltip, colors from tokens). Waterfall bars are custom SVG in `PhaseWaterfall` (no chart library needed).

## Accessibility
WCAG 2.2 AA · keyboard reachable everything (Radix) · visible focus ring · `prefers-reduced-motion` respected · `jsx-a11y` lint · axe checks in the dashboard's own Playwright E2E tests.
