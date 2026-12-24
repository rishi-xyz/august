/** Visible keyboard focus ring for interactive elements (design-system.md, WCAG 2.2 AA). */
export const focusRing =
  "focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 focus-visible:ring-offset-background focus-visible:outline-none";

/**
 * A bordered list or table of rows. Inside a `Panel` it drops its own box and
 * runs to the panel's edges, with the panel's padding on its outer cells.
 */
export const flushInPanel =
  "rounded-lg border border-border bg-background in-data-panel:-mx-4 in-data-panel:rounded-none in-data-panel:border-x-0 in-data-panel:last:-mb-4 in-data-panel:last:rounded-b-lg in-data-panel:last:border-b-0 sm:in-data-panel:-mx-5 sm:in-data-panel:last:-mb-5";

/** Layout of a form in a panel: one column, no wider than its longest answer needs. */
export const formLayout = "grid max-w-xl grid-cols-1 gap-4";
