/**
 * Locator strategy: which way of finding an element the agent records into a
 * flow script. Stable locators keep cached replay deterministic, so the agent
 * always prefers the most semantic candidate (see
 * .docs/03-architecture/test-agent.md, "Explore loop").
 */

/** The kinds of locator the agent can record, matching Playwright's locator APIs. */
export type LocatorKind = "role" | "label" | "testId" | "text" | "css";

/** Preference order, most stable first. Defined once (rule R2). */
export const LOCATOR_PREFERENCE: readonly LocatorKind[] = [
  "role",
  "label",
  "testId",
  "text",
  "css",
];

/** One way to find an element, e.g. `{ kind: "role", value: "button", name: "Save" }`. */
export interface LocatorCandidate {
  kind: LocatorKind;
  value: string;
  /** Accessible name, for `role` locators. */
  name?: string;
  /** How many elements on the page this candidate matches right now. */
  matchCount: number;
}

/**
 * Picks the most stable candidate that matches exactly one element.
 * Returns `undefined` when no candidate is unique: the caller must not record an ambiguous step.
 */
export function pickBestLocator(
  candidates: readonly LocatorCandidate[],
): LocatorCandidate | undefined {
  const unique = candidates.filter((c) => c.matchCount === 1);
  return unique.reduce<LocatorCandidate | undefined>(
    (best, c) => (best === undefined || rank(c.kind) < rank(best.kind) ? c : best),
    undefined,
  );
}

/** Position of `kind` in the preference order; lower is more stable. */
function rank(kind: LocatorKind): number {
  return LOCATOR_PREFERENCE.indexOf(kind);
}
