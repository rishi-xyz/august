/**
 * Flow execution (checklist 4.3, .docs/03-architecture/test-agent.md,
 * "Capture"): runs a flow's recorded steps in a fresh browser context and
 * captures a screenshot per step, a video, a Playwright trace, the console
 * and a HAR (no bodies), with per-step timing. No model is involved.
 *
 * Secrets: password inputs and the config's mask_selectors are masked in
 * screenshots and blurred in the video; text artifacts are scrubbed of
 * test-user variables and cookies before they leave the sandbox.
 *
 * With coverage on, the run also reports which of the app's sources its
 * scripts executed (coverage.ts), for impact mode (4.5).
 */
import { mkdir, writeFile } from "node:fs/promises";
import { join } from "node:path";

import type { ArtifactKind } from "@august/shared";
import type { Browser, Page } from "playwright";

import {
  hideVars,
  isStepError,
  runStep,
  stepCode,
  type Action,
  type Step,
  type StepContext,
} from "../explore/steps";
import type { Target } from "../explore/target";
import type { LLM } from "../llm/gateway";
import { startCoverage, stopCoverage } from "./coverage";
import { heal, healable } from "./heal";
import { scrubFile, scrubZip } from "./scrub";

/** What running a flow needs. */
export interface RunOptions extends Partial<Pick<StepContext, "vars" | "timeout">> {
  browser: Browser;
  /** The app's base URL. */
  baseURL: string;
  steps: readonly Step[];
  /** CSS selectors to mask in screenshots and video (august.yml flows.mask_selectors). */
  maskSelectors?: readonly string[];
  /** Where to write the artifacts; created if missing. */
  outDir: string;
  /** Heal steps whose target no longer matches with this model; off when absent. */
  heal?: LLM;
  /** Record which of the app's sources the run executed (Chromium only). */
  coverage?: boolean;
}

/** How a step went. */
export type StepStatus = "passed" | "failed" | "skipped";

/** One step's outcome. */
export interface StepResult {
  /** Position in the flow, from 1. */
  index: number;
  action: Action;
  /** The step as Playwright code. */
  code: string;
  status: StepStatus;
  durationMs: number;
  /** Screenshot after the step (or at its failure). */
  screenshot?: string;
  /** Why the step failed, scrubbed. */
  error?: string;
  /** The target the step had before healing replaced it. */
  healedFrom?: Target;
}

/** A file the run produced. */
export interface Artifact {
  kind: ArtifactKind;
  path: string;
  contentType: string;
}

/** A flow run's outcome. */
export interface FlowRunResult {
  status: "passed" | "failed";
  durationMs: number;
  steps: StepResult[];
  /** Video, trace, HAR and console log; step screenshots are listed too. */
  artifacts: Artifact[];
  /** Set when a step was healed: the flow's steps as they now pass, a new version to review. */
  healed?: Step[];
  /**
   * With coverage on: the sources the app's scripts executed, as their
   * source maps name them (runner/impact resolves them to repository
   * files). Absent when coverage could not be recorded.
   */
  coverage?: string[];
}

/** Always masked: what a password field holds. */
const ALWAYS_MASKED = ["input[type=password]"];

/** An init script that blurs selectors in every page, so the video never shows them. */
export function blurScript(selectors: readonly string[]): string {
  const css = `${selectors.join(", ")} { filter: blur(12px) !important; }`;
  return `document.addEventListener("DOMContentLoaded", () => {
  const s = document.createElement("style");
  s.textContent = ${JSON.stringify(css)};
  document.head.append(s);
});`;
}

/** Runs a flow's steps with full capture; a failed step skips the rest. */
export async function runFlow(o: RunOptions): Promise<FlowRunResult> {
  const ctx: StepContext = { baseURL: o.baseURL, vars: o.vars ?? {}, timeout: o.timeout ?? 10_000 };
  const masked = [...ALWAYS_MASKED, ...(o.maskSelectors ?? [])];
  const file = (name: string) => join(o.outDir, name);
  await mkdir(o.outDir, { recursive: true });

  const context = await o.browser.newContext({
    baseURL: o.baseURL,
    recordVideo: { dir: o.outDir },
    recordHar: { path: file("network.har"), content: "omit" },
  });
  if (o.maskSelectors?.length) await context.addInitScript(blurScript(o.maskSelectors));
  await context.tracing.start({ screenshots: true, snapshots: true });
  const page = await context.newPage();
  const consoleLines: string[] = [];
  page.on("console", (m) => consoleLines.push(`[${m.type()}] ${m.text()}`));
  page.on("pageerror", (e) => consoleLines.push(`[pageerror] ${e.message}`));

  const start = Date.now();
  const r: Running = { page, ctx, masked, file, heal: o.heal, results: [], steps: [] };
  let coverage: string[] | undefined;
  try {
    // Coverage is a by-product: failing to record it never fails the flow.
    const covering = o.coverage === true && (await startCoverage(page).catch(() => false));
    for (const step of o.steps) await runOne(r, step);
    if (covering)
      coverage = await stopCoverage(page, new URL(o.baseURL).origin).catch(() => undefined);
  } finally {
    await context.tracing.stop({ path: file("trace.zip") });
    const video = page.video();
    await context.close();
    await video?.saveAs(file("video.webm"));
    await video?.delete();
  }
  const durationMs = Date.now() - start;
  await writeFile(file("console.log"), consoleLines.join("\n"));
  await Promise.all([
    scrubFile(file("network.har"), ctx.vars),
    scrubFile(file("console.log"), ctx.vars),
    scrubZip(file("trace.zip"), ctx.vars),
  ]);

  const artifacts: Artifact[] = [
    { kind: "video", path: file("video.webm"), contentType: "video/webm" },
    { kind: "trace", path: file("trace.zip"), contentType: "application/zip" },
    { kind: "har", path: file("network.har"), contentType: "application/json" },
    { kind: "log", path: file("console.log"), contentType: "text/plain" },
    ...r.results.flatMap((s) =>
      s.screenshot
        ? [{ kind: "screenshot" as const, path: s.screenshot, contentType: "image/png" }]
        : [],
    ),
  ];
  const status = r.results.every((s) => s.status === "passed") ? "passed" : "failed";
  const healed = r.results.some((s) => s.healedFrom !== undefined);
  return {
    status,
    durationMs,
    steps: r.results,
    artifacts,
    ...(healed && { healed: r.steps }),
    ...(coverage !== undefined && { coverage }),
  };
}

/** A flow run in progress. */
interface Running {
  page: Page;
  ctx: StepContext;
  masked: readonly string[];
  file: (name: string) => string;
  heal: LLM | undefined;
  results: StepResult[];
  /** The steps as run: healed steps replace the ones they fixed. */
  steps: Step[];
}

/** Runs (or skips) one step, healing it if it can, and takes its screenshot. */
async function runOne(r: Running, step: Step): Promise<void> {
  const index = r.results.length + 1;
  const prev = r.results.at(-1)?.status;
  if (prev === "failed" || prev === "skipped") {
    r.steps.push(step);
    r.results.push({
      index,
      action: step.action,
      code: stepCode(step),
      status: "skipped",
      durationMs: 0,
    });
    return;
  }
  const t0 = Date.now();
  const { ran, error, healedFrom } = await attempt(r, step);
  const durationMs = Date.now() - t0;
  const screenshot = r.file(`step-${String(index).padStart(3, "0")}.png`);
  const shot = await r.page
    .screenshot({
      path: screenshot,
      mask: r.masked.map((m) => r.page.locator(m)),
      timeout: r.ctx.timeout,
    })
    .then(() => true)
    .catch(() => false);
  r.steps.push(ran);
  r.results.push({
    index,
    action: ran.action,
    code: stepCode(ran),
    status: error === undefined ? "passed" : "failed",
    durationMs,
    ...(shot && { screenshot }),
    ...(error !== undefined && { error }),
    ...(healedFrom !== undefined && { healedFrom }),
  });
}

/** Runs step; when its target no longer matches and healing is on, heals it. */
async function attempt(
  r: Running,
  step: Step,
): Promise<{ ran: Step; error?: string; healedFrom?: Target }> {
  try {
    await runStep(r.page, step, r.ctx);
    return { ran: step };
  } catch (err) {
    if (!isStepError(err)) throw err;
    const error = hideVars(err.message.split("\n")[0] ?? "", r.ctx.vars);
    if (r.heal === undefined || !healable(step, err) || !("target" in step))
      return { ran: step, error };
    const h = await heal(r.page, step, error, r.heal, r.ctx);
    if ("healed" in h) return { ran: h.healed, healedFrom: step.target };
    return { ran: step, error: `${error}; healing failed: ${h.failed}` };
  }
}
