/**
 * Targets: how a step names the element it acts on. The model writes a
 * semantic locator (role and name, label, test ID, text, or CSS as a last
 * resort); the agent acts only when it matches exactly one element, and
 * records the most stable unique locator it can find for that element
 * (.docs/03-architecture/test-agent.md, "Explore loop").
 */
import type { Locator, Page } from "playwright";
import { z } from "zod";

import {
  LOCATOR_PREFERENCE,
  pickBestLocator,
  type LocatorCandidate,
  type LocatorKind,
} from "../locator/strategy";

/** A step's target, as the model writes it and as flows store it. */
export const Target = z
  .object({
    kind: z.enum(LOCATOR_PREFERENCE as [LocatorKind, ...LocatorKind[]]),
    value: z.string().min(1).max(500),
    name: z.string().min(1).max(500).exactOptional(),
  })
  .strict()
  .describe(
    'The element: {kind:"role", value:"button", name:"Save"} (ARIA role and accessible name), ' +
      '{kind:"label", value:"Email"}, {kind:"testId", value:"save-btn"}, {kind:"text", value:"Sign out"}, ' +
      'or {kind:"css", value:"form > button"} as a last resort. Prefer them in that order.',
  );
/** A step's target. */
export type Target = z.infer<typeof Target>;

/** Playwright's ARIA role names. */
type Role = Parameters<Page["getByRole"]>[0];

/** The Playwright locator for t. Names and text match exactly. */
export function locate(page: Page, t: Target): Locator {
  switch (t.kind) {
    case "role":
      return page.getByRole(
        t.value as Role,
        t.name === undefined ? {} : { name: t.name, exact: true },
      );
    case "label":
      return page.getByLabel(t.value, { exact: true });
    case "testId":
      return page.getByTestId(t.value);
    case "text":
      return page.getByText(t.value, { exact: true });
    case "css":
      return page.locator(t.value);
  }
}

/** The Playwright code for t, e.g. `page.getByRole("button", { name: "Save", exact: true })`. */
export function targetCode(t: Target): string {
  const q = JSON.stringify;
  switch (t.kind) {
    case "role":
      return t.name === undefined
        ? `page.getByRole(${q(t.value)})`
        : `page.getByRole(${q(t.value)}, { name: ${q(t.name)}, exact: true })`;
    case "label":
      return `page.getByLabel(${q(t.value)}, { exact: true })`;
    case "testId":
      return `page.getByTestId(${q(t.value)})`;
    case "text":
      return `page.getByText(${q(t.value)}, { exact: true })`;
    case "css":
      return `page.locator(${q(t.value)})`;
  }
}

/**
 * A pattern for want that ignores case and everything but letters and
 * digits: models drop the emoji and symbols of a name ("🎨 Create a room").
 * Undefined when want has neither.
 */
function loosely(want: string): RegExp | undefined {
  const words = want.match(/[\p{L}\p{N}]+/gu);
  if (words === null) return undefined;
  const other = "[^\\p{L}\\p{N}]";
  return new RegExp(`^${other}*${words.join(`${other}+`)}${other}*$`, "iu");
}

/** What finds t's element by a name or text that is only nearly right, for the kinds a person reads. */
function nearly(page: Page, t: Target): Locator | undefined {
  const want = loosely(t.kind === "role" ? (t.name ?? "") : t.value);
  if (want === undefined) return undefined;
  if (t.kind === "role") return page.getByRole(t.value as Role, { name: want });
  return t.kind === "text" ? page.getByText(want) : undefined;
}

/** The role and accessible name of loc's element, as its line of the page snapshot says: `- button "🎨 Create a room"`. */
export async function roleAndName(loc: Locator): Promise<{ role: string; name?: string }> {
  let line = ((await loc.ariaSnapshot()).split("\n")[0] ?? "").replace(/^- /, "");
  // YAML quotes a line with special characters whole.
  if (line.startsWith("'")) line = line.replace(/^'|':?$/g, "").replaceAll("''", "'");
  const [, role = "", name] = /^([\w-]+)(?: ("(?:[^"\\]|\\.)*"))?/.exec(line) ?? [];
  return { role, ...(name !== undefined && { name: JSON.parse(name) as string }) };
}

/** t with the real name or text of loc's element; undefined unless that names exactly one. */
async function corrected(page: Page, t: Target, loc: Locator): Promise<Target | undefined> {
  if ((await loc.count()) !== 1) return undefined;
  let real: Target;
  if (t.kind === "role") {
    const { name } = await roleAndName(loc);
    if (!name) return undefined;
    real = { ...t, name };
  } else {
    real = { ...t, value: (await loc.innerText()).replace(/\s+/g, " ").trim() };
  }
  return (await locate(page, real).count()) === 1 ? real : undefined;
}

/** A target that matched no element or several. */
export class AmbiguousTarget extends Error {}

/**
 * Waits up to timeout ms for t to match, then requires exactly one element,
 * and returns the most stable unique target for it: t itself, or the
 * element's test ID when t ranks below one (text or CSS). With lenient, a
 * name wrong only in its symbols or case is corrected when one element fits.
 */
export async function resolve(
  page: Page,
  t: Target,
  timeout: number,
  lenient = false,
): Promise<Target> {
  const loc = locate(page, t);
  const near = lenient ? nearly(page, t) : undefined;
  await (near ? loc.or(near) : loc)
    .first()
    .waitFor({ state: "attached", timeout })
    .catch(() => undefined);
  const count = await loc.count();
  if (count === 0 && near !== undefined) {
    const real = await corrected(page, t, near);
    if (real !== undefined) return resolve(page, real, timeout);
  }
  if (count !== 1) {
    throw new AmbiguousTarget(
      `${targetCode(t)} matches ${String(count)} elements; name exactly one (add a role name, or use a label or test ID)`,
    );
  }
  const testId = await loc.getAttribute("data-testid");
  const candidates: LocatorCandidate[] = [
    { kind: t.kind, value: t.value, matchCount: 1, ...(t.name !== undefined && { name: t.name }) },
  ];
  if (testId) {
    candidates.push({
      kind: "testId",
      value: testId,
      matchCount: await locate(page, { kind: "testId", value: testId }).count(),
    });
  }
  const best = pickBestLocator(candidates);
  return best === undefined || best.kind === t.kind ? t : { kind: best.kind, value: best.value };
}
