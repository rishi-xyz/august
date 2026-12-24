/**
 * The crawl (checklist 4.13, .docs/03-architecture/test-agent.md, "Crawl"):
 * tries every control the app shows, without a model. Each control is tried
 * once, in the first place it is found: fields are filled in, then links and
 * buttons are pressed. What a press brings up is searched for new controls,
 * and a screen is reached again by repeating the steps that led to it, in a
 * fresh browser context. A problem is reproduced once before it is reported.
 */
import { mkdir } from "node:fs/promises";
import { join } from "node:path";

import type { components } from "@august/shared";
import type { BrowserContext, Page } from "playwright";

import type { Traffic } from "../api/traffic";
import type { Issue } from "../explore/explore";
import { globRe, pageKey } from "../explore/graph";
import {
  hideVars,
  isStepError,
  runStep,
  type Step,
  stepCode,
  type StepContext,
} from "../explore/steps";
import { locate } from "../explore/target";
import { blurScript, type CaptureOptions, shooter } from "../run/capture";
import { type Control, controls, stepsFor } from "./controls";
import { type Problem, Watch } from "./watch";

/** Most controls tried in one crawl. */
export const MAX_CONTROLS = 300;
/** Most steps that lead to a screen. */
const MAX_DEPTH = 40;
/** Of controls that differ only by their place in a list, how many are tried. */
const MAX_ALIKE = 8;
/** Most problems reported. */
const MAX_ISSUES = 20;
/** Tried last on their screen: they end the session or remove what other controls need. */
const LAST = /\b(log ?out|sign ?out|delete|remove|leave|quit|exit|reset|cancel|close|abort)\b/i;

/** How trying a control went. */
export type ControlOutcome = "worked" | "no_effect" | "failed" | "skipped";

/** One control and how trying it went. */
export interface ControlResult {
  name: string;
  role: string;
  /** The page it is on, IDs in its path as ":id". */
  page: string;
  outcome: ControlOutcome;
  /** Why it failed or was skipped. */
  note?: string;
}

/** A problem the crawl found and tried once more. */
export interface CrawlIssue extends Issue {
  reproduction: components["schemas"]["Reproduction"];
}

/** Why the crawl stopped. */
export type CrawlStop = "done" | "time" | "cap";

/** What the crawl found. */
export interface CrawlResult {
  /** Every control found, tried or not. */
  controls: ControlResult[];
  /** The pages seen (pageKey). */
  pages: string[];
  issues: CrawlIssue[];
  stop: CrawlStop;
  /** Why the app could not be opened at all. */
  error?: string;
}

/** What crawling needs. */
export interface CrawlOptions
  extends Omit<CaptureOptions, "vars" | "timeout">, Partial<Pick<StepContext, "vars" | "timeout">> {
  /** The crawl stops by itself after this long. */
  timeLimitMs?: number;
  maxControls?: number;
  /** Paths left alone (august.yml flows.explore.ignore_paths); "**" matches anything. */
  ignorePaths?: readonly string[];
  /** Records what the pages ask the backend. */
  traffic?: Traffic;
}

/** A screen to try: the controls first seen there, and how to get to it. */
interface Screen {
  /** Ways there, shortest first. */
  ways: Step[][];
  controls: Control[];
}

/** An open browser context on a screen. */
interface Session {
  context: BrowserContext;
  page: Page;
  watch: Watch;
  shoot: (path: string) => Promise<boolean>;
  /** Every step done since it opened. */
  steps: Step[];
}

/** Tries every control of the app. */
export async function crawl(o: CrawlOptions): Promise<CrawlResult> {
  await mkdir(o.outDir, { recursive: true });
  return new Crawler(o).run();
}

class Crawler {
  readonly #o: CrawlOptions;
  readonly #ctx: StepContext;
  readonly #origin: string;
  readonly #deadline: number;
  readonly #ignored: RegExp[];
  readonly #results = new Map<string, ControlResult>();
  readonly #alike = new Map<string, number>();
  readonly #problems = new Set<string>();
  readonly #pages = new Set<string>();
  readonly #issues: CrawlIssue[] = [];
  readonly #queue: Screen[] = [];
  readonly #known = new Map<string, Control>();
  #tried = 0;
  /** Why a screen could not be reached last. */
  #lost = "";

  constructor(o: CrawlOptions) {
    this.#o = o;
    this.#ctx = { baseURL: o.baseURL, vars: o.vars ?? {}, timeout: o.timeout ?? 2_000 };
    this.#origin = new URL(o.baseURL).origin;
    this.#deadline = Date.now() + (o.timeLimitMs ?? Infinity);
    this.#ignored = (o.ignorePaths ?? []).map(globRe);
  }

  async run(): Promise<CrawlResult> {
    const start: Step = { action: "goto", url: new URL(this.#o.baseURL).pathname };
    const first = await this.#open([start]);
    if (first !== undefined) {
      await this.#report(first, first.watch.take(), [start], []);
      await this.#discover(first, [[start]]);
      await first.context.close();
    }
    for (let s = this.#queue.shift(); s !== undefined; s = this.#queue.shift()) {
      if (this.#stop() !== undefined) this.#queue.unshift(s);
      if (this.#stop() !== undefined) break;
      await this.#screen(s);
    }
    const stop = this.#stop();
    const left = [...this.#results.values()].filter(
      (r) => r.outcome === "skipped" && r.note === WAITING,
    );
    for (const r of left) r.note = LEFT[stop ?? "done"];
    return {
      controls: [...this.#results.values()],
      pages: [...this.#pages],
      issues: this.#issues,
      stop: left.length === 0 ? "done" : (stop ?? "done"),
      ...(first === undefined && { error: this.#lost }),
    };
  }

  /** Why the crawl must stop now, if it must. */
  #stop(): CrawlStop | undefined {
    if (Date.now() >= this.#deadline) return "time";
    return this.#tried >= (this.#o.maxControls ?? MAX_CONTROLS) ? "cap" : undefined;
  }

  /** Opens a fresh browser context and does steps in it; undefined when they no longer work. */
  async #open(steps: readonly Step[]): Promise<Session | undefined> {
    const context = await this.#o.browser.newContext({ baseURL: this.#o.baseURL });
    const masks = this.#o.maskSelectors ?? [];
    if (masks.length > 0) await context.addInitScript(blurScript(masks));
    const page = await context.newPage();
    this.#o.traffic?.watch(page);
    page.on("dialog", (d) => void d.accept().catch(() => undefined));
    context.on("page", (p) => void (p === page ? undefined : p.close().catch(() => undefined)));
    const s: Session = {
      context,
      page,
      watch: new Watch(page, this.#origin),
      shoot: shooter(page, masks, this.#ctx.timeout),
      steps: [],
    };
    for (const step of steps) {
      // On a slow page the way back alone can take minutes.
      const error = this.#stop() === "time" ? "time ran out" : await this.#do(s, step);
      if (error !== undefined) {
        this.#lost = error;
        await context.close();
        return undefined;
      }
    }
    await settle(s);
    return s;
  }

  /** Does step in s; returns why it could not be done. */
  async #do(s: Session, step: Step): Promise<string | undefined> {
    try {
      s.watch.forget();
      await runStep(s.page, step, this.#ctx);
      s.steps.push(step);
      return undefined;
    } catch (err) {
      if (!isStepError(err)) throw err;
      return hideVars(reason(err), this.#ctx.vars);
    }
  }

  /** Queues the controls on s's page that were not seen before as a screen reached by ways. */
  async #discover(s: Session, ways: Step[][]): Promise<void> {
    this.#pages.add(pageKey(s.page.url()));
    if (new URL(s.page.url()).origin !== this.#origin) return;
    const fresh: Control[] = [];
    for (const c of await controls(s.page, this.#origin, this.#ctx.vars, this.#known)) {
      if (this.#results.has(c.id)) continue;
      const alike = (this.#alike.get(c.group) ?? 0) + 1;
      this.#alike.set(c.group, alike);
      const skip = this.#isIgnored(c)
        ? "its path is in ignore_paths"
        : (c.skip ??
          (alike > MAX_ALIKE ? `like ${String(MAX_ALIKE)} others that were tried` : undefined));
      this.#results.set(c.id, {
        name: hideVars(c.name, this.#ctx.vars),
        role: c.role,
        page: c.page,
        outcome: "skipped",
        note: skip ?? WAITING,
      });
      if (skip === undefined) fresh.push(c);
    }
    if (fresh.length > 0) this.#queue.push({ ways, controls: fresh });
  }

  #isIgnored(c: Control): boolean {
    const to = c.id.startsWith("link ") ? c.id.slice("link ".length) : c.page;
    return this.#ignored.some((re) => re.test(to) || re.test(c.page));
  }

  /** Tries the controls of one screen. */
  async #screen(screen: Screen): Promise<void> {
    const fields = screen.controls.filter((c) => c.kind === "field" || c.kind === "choice");
    const presses = screen.controls
      .filter((c) => !fields.includes(c))
      .sort((a, b) => Number(LAST.test(a.name)) - Number(LAST.test(b.name)));
    // A form sent empty first: what the app does without the values it needs.
    if (fields.length > 0) await this.#pressEmpty(screen, presses);

    let s: Session | undefined;
    const reopen = async (): Promise<boolean> => {
      await s?.context.close();
      s = undefined;
      for (const way of screen.ways) {
        s = way.length <= MAX_DEPTH ? await this.#open(way) : undefined;
        if (s === undefined) continue;
        s.watch.take(); // what happens on the way is reported where it is found
        for (const c of fields) if (this.#stop() !== "time") await this.#try(s, c, stepsFor(c));
        return true;
      }
      return false;
    };
    let open = await reopen();
    for (const c of presses) {
      if (this.#stop() !== undefined) break;
      if (open && s !== undefined && !(await isThere(s.page, c))) open = await reopen();
      if (this.#stop() === "time") break;
      if (!open || s === undefined) {
        this.#note(c, "failed", "the crawl could not get back to it");
        open = await reopen();
        continue;
      }
      await this.#press(s, c, screen);
    }
    await s?.context.close();
  }

  /** Presses c in s, notes how it went, and looks for new controls. */
  async #press(s: Session, c: Control, screen: Screen): Promise<void> {
    const way = [...(screen.ways[0] ?? []), ...this.#fills(screen)];
    const steps = stepsFor(c);
    const before = [...s.steps];
    await this.#try(s, c, steps);
    // The short way first: what was pressed in between may not matter.
    await this.#discover(s, [
      [...way, ...steps],
      [...before, ...steps],
    ]);
  }

  /** The steps that fill in screen's fields, for those that could be. */
  #fills(screen: Screen): Step[] {
    return screen.controls
      .filter((c) => c.kind !== "click" && c.kind !== "canvas")
      .filter((c) => this.#results.get(c.id)?.outcome !== "failed")
      .flatMap(stepsFor);
  }

  /** Does the steps of c in s and notes the outcome and what went wrong. */
  async #try(s: Session, c: Control, steps: Step[]): Promise<void> {
    const again = this.#results.get(c.id)?.note !== WAITING;
    if (!again) this.#tried++;
    const way = [...s.steps];
    const before = { look: await look(s.page), sent: s.watch.sent };
    let error: string | undefined;
    for (const step of steps) {
      error ??= await this.#do(s, step);
    }
    await settle(s);
    if (!again) {
      const changed =
        s.page.isClosed() || s.watch.sent > before.sent || (await look(s.page)) !== before.look;
      if (error !== undefined) this.#note(c, "failed", error);
      else this.#note(c, changed ? "worked" : "no_effect");
    }
    await this.#report(s, s.watch.take(), way, steps);
  }

  #note(c: Control, outcome: ControlOutcome, note?: string): void {
    const r = this.#results.get(c.id);
    if (r?.note !== WAITING) return;
    r.outcome = outcome;
    delete r.note;
    if (note !== undefined) r.note = note;
  }

  /** Presses a form's buttons with nothing filled in, only to see whether that breaks the app. */
  async #pressEmpty(screen: Screen, presses: Control[]): Promise<void> {
    const way = screen.ways[0] ?? [];
    let s: Session | undefined;
    for (const c of presses.filter((p) => p.role === "button")) {
      if (this.#stop() !== undefined) break;
      if (s === undefined || !(await isThere(s.page, c))) {
        await s?.context.close();
        s = await this.#open(way);
        if (s === undefined) return;
        s.watch.take();
      }
      const before = [...s.steps];
      const steps = stepsFor(c);
      for (const step of steps) await this.#do(s, step);
      await settle(s);
      await this.#report(s, s.watch.take(), before, steps);
    }
    await s?.context.close();
  }

  /** Reports problems not seen before that came up when steps were done after way. */
  async #report(s: Session, problems: Problem[], way: Step[], steps: Step[]): Promise<void> {
    for (const p of problems) {
      if (this.#problems.has(p.key) || this.#issues.length >= MAX_ISSUES) continue;
      this.#problems.add(p.key);
      const file = join(
        this.#o.outDir,
        `crawl-issue-${String(this.#issues.length + 1).padStart(3, "0")}.png`,
      );
      const shot = await s.shoot(file);
      const url = s.page.url();
      const all = [...way, ...steps];
      const failures = (await this.#again(all, p.key)) ? 1 : 0;
      this.#issues.push({
        title: hideVars(p.title, this.#ctx.vars),
        // Neither repeatable nor surely the app's own: worth a line, not an alarm.
        severity: p.blocked && failures === 0 ? "info" : p.severity,
        detail: hideVars(
          `${p.detail}\n\nIt happened after \`${stepCode(steps.at(-1) ?? way.at(-1) ?? { action: "goto", url: "/" })}\`.`,
          this.#ctx.vars,
        ),
        url,
        steps: all,
        ...(shot && { screenshot: file }),
        reproduction: { attempts: 1, failures },
      });
    }
  }

  /** Whether the problem comes up again when steps are done in a fresh context. */
  async #again(steps: Step[], key: string): Promise<boolean> {
    const s = await this.#open(steps);
    if (s === undefined) return false;
    const again = s.watch.take().some((p) => p.key === key);
    await s.context.close();
    return again;
  }
}

/** Why a control was never tried, by how the crawl ended. */
const LEFT = {
  cap: "the crawl reached its limit",
  time: "time ran out",
  done: "the crawl could not get back to it",
};

/** The note of a control not tried yet. */
const WAITING = "waiting";

/** Whether c is on page now. */
async function isThere(page: Page, c: Control): Promise<boolean> {
  if (page.isClosed()) return false;
  const loc = locate(page, c.target);
  return (await loc.count()) === 1 && (await loc.isVisible());
}

/** What page shows, to tell whether something changed: its address, markup and what fields hold. */
async function look(page: Page): Promise<string> {
  const js = `location.href + document.documentElement.outerHTML +
    [...document.querySelectorAll("input,textarea,select")].map((e) => e.value + e.checked).join()`;
  return page.evaluate<string>(js).catch(() => "");
}

/** Waits until page stopped changing, clocks and counters aside, for at most a few seconds. */
async function settle({ page, watch }: Pick<Session, "page" | "watch">): Promise<void> {
  const until = Date.now() + 3_000;
  await page.waitForLoadState("domcontentloaded", { timeout: 3_000 }).catch(() => undefined);
  const still = async () => (await look(page)).replace(/\d+/g, "#");
  let last = await still();
  for (let same = 0; same < 2 && Date.now() < until;) {
    await page.waitForTimeout(100).catch(() => undefined);
    const now = await still();
    same = now === last && !watch.waiting ? same + 1 : 0;
    last = now;
  }
}

/** A step error's first line, in plain words where Playwright's own are not. */
function reason(err: Error): string {
  const m = err.message;
  const over = /<(\w+)[^>]*>.*? intercepts pointer events/.exec(m);
  if (over !== null) return `something covers it (<${over[1] ?? ""}>)`;
  if (/element is not (visible|stable|enabled)/.test(m))
    return `it is ${/not (?:visible|stable|enabled)/.exec(m)?.[0] ?? "not ready"}`;
  const late = /Timeout (\d+)ms exceeded/.exec(m);
  if (late !== null)
    return `it did not react within ${String(Math.round(Number(late[1]) / 1000))} s`;
  if (m.includes(" matches 0 elements")) return "it was gone when its turn came";
  return (m.split("\n")[0] ?? "").slice(0, 300);
}
