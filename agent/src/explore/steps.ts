/**
 * Steps: the actions and assertions a flow is made of. A recorded flow is a
 * list of structured steps, replayed by running them (never by evaluating
 * generated code), plus the equivalent Playwright script for people to read
 * and export.
 *
 * Values may name test-user variables as {{name}}: the model writes the
 * name, the agent fills in the value, so passwords never reach the model.
 */
import type { Page } from "playwright";
import { z } from "zod";

import { AmbiguousTarget, locate, resolve, Target, targetCode } from "./target";

const text = (max: number) => z.string().min(1).max(max);

/** Each step's arguments, by action. Defined once: tools and flows use them. */
export const StepArgs = {
  goto: z
    .object({
      url: text(2000).describe("A path in the app, e.g. /settings, or a URL on its origin."),
    })
    .strict(),
  click: z.object({ target: Target }).strict(),
  fill: z
    .object({
      target: Target,
      value: z
        .string()
        .max(2000)
        .describe("The text to type; {{name}} inserts a test-user variable."),
    })
    .strict(),
  select: z
    .object({ target: Target, option: text(500).describe("The option's label or value.") })
    .strict(),
  press: z
    .object({ target: Target, key: text(50).describe('A key such as "Enter" or "Control+A".') })
    .strict(),
  assert_visible: z.object({ target: Target }).strict(),
  assert_text: z
    .object({ target: Target, text: text(500).describe("Text the element must contain.") })
    .strict(),
  wait_for: z.object({ target: Target }).strict(),
} as const;

/** A step's action. */
export type Action = keyof typeof StepArgs;
/** A step of one action, as an intersection. */
type Recorded<A extends Action> = { action: A } & z.infer<(typeof StepArgs)[A]>;
/** One recorded step: the contract's Step (checked in contract.test.ts). */
export type Step = { [A in Action]: { [K in keyof Recorded<A>]: Recorded<A>[K] } }[Action];

/** What running steps needs. */
export interface StepContext {
  /** The app's base URL; goto stays on its origin. */
  baseURL: string;
  /** Test-user variables for {{name}}. */
  vars: Readonly<Record<string, string>>;
  /** How long a step waits for its element, in ms. */
  timeout: number;
  /** Correct a target whose name is wrong only in symbols or case. For exploring; a replay must notice a renamed element. */
  lenient?: boolean;
}

/** A step that could not run; its message is for the model. */
export class StepFailed extends Error {}

/**
 * Whether err means the step failed (the app did not behave), as opposed to
 * a bug in the agent: a refused step, a target not matching one element, or
 * Playwright's own errors (timeouts, detached elements).
 */
export function isStepError(err: unknown): err is Error {
  return (
    err instanceof StepFailed ||
    err instanceof AmbiguousTarget ||
    (err instanceof Error && (err.name === "TimeoutError" || /^(locator|page)\./.test(err.message)))
  );
}

const VAR = /\{\{(\w+)\}\}/g;
const HAS_VAR = /\{\{\w+\}\}/;

/**
 * t with every variable's value replaced by its {{name}}, longest first:
 * applied to all text that leaves the sandbox (model input, artifacts).
 */
export function hideVars(t: string, vars: StepContext["vars"]): string {
  return Object.entries(vars)
    .filter(([, v]) => v !== "")
    .sort(([, a], [, b]) => b.length - a.length)
    .reduce((out, [name, v]) => out.split(v).join(`{{${name}}}`), t);
}

/** value with each {{name}} replaced by its variable. */
function fillIn(value: string, vars: StepContext["vars"]): string {
  return value.replace(VAR, (_, name: string) => {
    const v = vars[name];
    if (v === undefined) throw new StepFailed(`no variable {{${name}}}`);
    return v;
  });
}

/** The URL of a goto, refused when it leaves the app's origin. */
function appURL(url: string, baseURL: string): string {
  const base = new URL(baseURL);
  const u = new URL(url, base);
  if (u.origin !== base.origin) throw new StepFailed(`${url} is outside the app (${base.origin})`);
  return u.href;
}

/**
 * Runs step on page. Returns the step as it should be recorded: with each
 * target replaced by the most stable unique one for its element, and a URL
 * by its path, because the app has another address in the next run.
 */
export async function runStep(page: Page, step: Step, ctx: StepContext): Promise<Step> {
  if (step.action === "goto") {
    const url = new URL(appURL(step.url, ctx.baseURL));
    await page.goto(url.href);
    return { ...step, url: url.pathname + url.search + url.hash };
  }
  const timeout = await patience(page, ctx.timeout);
  const target = await resolve(page, step.target, timeout, ctx.lenient);
  const loc = locate(page, target);
  const opts = { timeout };
  switch (step.action) {
    case "click":
      await freePointer(page);
      await loc.click(opts);
      break;
    case "fill":
      await loc.fill(fillIn(step.value, ctx.vars), opts);
      break;
    case "select":
      await loc.selectOption(step.option, opts);
      break;
    case "press":
      await loc.press(step.key, opts);
      break;
    case "assert_visible":
    case "wait_for":
      await loc.waitFor({ state: "visible", ...opts });
      break;
    case "assert_text":
      await assertText(loc, step.text, timeout);
      break;
  }
  return { ...step, target };
}

/** How many frames a click may take: Playwright waits for the page to draw at every stage of it. */
const CLICK_FRAMES = 25;
/** The longest wait for one step on a page that draws slowly. */
const MAX_PATIENCE = 15_000;

/**
 * How long a step may take on page: ms, or longer when the page draws slowly.
 * A sandbox has no graphics card, so a 3D page may draw 2 frames a second,
 * and a click that works there takes several seconds.
 */
async function patience(page: Page, ms: number): Promise<number> {
  const frame = await page
    .evaluate<number>(
      `new Promise((ok) => {
        const start = performance.now();
        let left = 3;
        const next = () => (--left > 0 ? requestAnimationFrame(next) : ok((performance.now() - start) / 3));
        requestAnimationFrame(next);
        setTimeout(() => ok(0), 3000);
      })`,
    )
    .catch(() => 0);
  return Math.max(ms, Math.min(Math.round(frame * CLICK_FRAMES), MAX_PATIENCE));
}

/**
 * Releases the pointer when the page locked it, as a person does with Esc:
 * while a 3D view holds it, every click lands on that view.
 */
async function freePointer(page: Page): Promise<void> {
  await page.evaluate(`document.pointerLockElement && new Promise((ok) => {
    document.addEventListener("pointerlockchange", ok, { once: true });
    document.exitPointerLock();
    setTimeout(ok, 500);
  })`);
}

/** Waits up to timeout ms for loc's text to contain want. */
async function assertText(
  loc: ReturnType<typeof locate>,
  want: string,
  timeout: number,
): Promise<void> {
  const deadline = Date.now() + timeout;
  let got = "";
  do {
    got = await loc.innerText({ timeout });
    if (got.includes(want)) return;
    await new Promise((r) => setTimeout(r, 100));
  } while (Date.now() < deadline);
  throw new StepFailed(
    `the element's text is ${JSON.stringify(got.slice(0, 200))}, not containing ${JSON.stringify(want)}`,
  );
}

/** The Playwright code for a fill value: a literal, or vars for {{name}}. */
function valueCode(value: string): string {
  const parts = value.split(VAR);
  const code = parts
    .map((p, i) => (i % 2 === 1 ? `vars[${JSON.stringify(p)}]` : p === "" ? "" : JSON.stringify(p)))
    .filter((c) => c !== "");
  return code.length === 0 ? '""' : code.join(" + ");
}

/** The Playwright code for one step. */
export function stepCode(s: Step): string {
  const q = JSON.stringify;
  if (s.action === "goto") return `await page.goto(${q(s.url)});`;
  const loc = targetCode(s.target);
  switch (s.action) {
    case "click":
      return `await ${loc}.click();`;
    case "fill":
      return `await ${loc}.fill(${valueCode(s.value)});`;
    case "select":
      return `await ${loc}.selectOption(${q(s.option)});`;
    case "press":
      return `await ${loc}.press(${q(s.key)});`;
    case "assert_visible":
      return `await expect(${loc}).toBeVisible();`;
    case "assert_text":
      return `await expect(${loc}).toContainText(${q(s.text)});`;
    case "wait_for":
      return `await ${loc}.waitFor();`;
  }
}

/** A Playwright Test file that runs steps as the test name. */
export function flowScript(name: string, steps: readonly Step[]): string {
  const usesVars = steps.some((s) => s.action === "fill" && HAS_VAR.test(s.value));
  const lines = [
    ...(usesVars
      ? ['const vars = JSON.parse(process.env.AUGUST_VARS ?? "{}") as Record<string, string>;']
      : []),
    ...steps.map(stepCode),
  ];
  return [
    'import { expect, test } from "@playwright/test";',
    "",
    `test(${JSON.stringify(name)}, async ({ page }) => {`,
    ...lines.map((l) => `  ${l}`),
    "});",
    "",
  ].join("\n");
}
