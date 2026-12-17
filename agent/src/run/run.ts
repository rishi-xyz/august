/**
 * Flow execution (checklist 4.3, .docs/03-architecture/test-agent.md,
 * "Capture"): runs a flow's recorded steps in a fresh browser context and
 * captures a screenshot per step, a video, a Playwright trace, the console
 * and a HAR (no bodies), with per-step timing. No model is involved.
 *
 * Secrets: password inputs and the config's mask_selectors are masked in
 * screenshots and blurred in the video; text artifacts are scrubbed of
 * test-user variables and cookies before they leave the sandbox.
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
  const steps: StepResult[] = [];
  try {
    for (const [i, step] of o.steps.entries()) {
      steps.push(
        await runOne(
          page,
          step,
          i + 1,
          steps.at(-1)?.status === "failed" || steps.at(-1)?.status === "skipped",
          ctx,
          masked,
          file,
        ),
      );
    }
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
    ...steps.flatMap((s) =>
      s.screenshot
        ? [{ kind: "screenshot" as const, path: s.screenshot, contentType: "image/png" }]
        : [],
    ),
  ];
  const status = steps.every((s) => s.status === "passed") ? "passed" : "failed";
  return { status, durationMs, steps, artifacts };
}

/** Runs (or skips) one step and takes its screenshot. */
async function runOne(
  page: Page,
  step: Step,
  index: number,
  skip: boolean,
  ctx: StepContext,
  masked: readonly string[],
  file: (name: string) => string,
): Promise<StepResult> {
  const base = { index, action: step.action, code: stepCode(step) };
  if (skip) return { ...base, status: "skipped", durationMs: 0 };
  const t0 = Date.now();
  let error: string | undefined;
  try {
    await runStep(page, step, ctx);
  } catch (err) {
    if (!isStepError(err)) throw err;
    error = hideVars(err.message.split("\n")[0] ?? "", ctx.vars);
  }
  const durationMs = Date.now() - t0;
  const screenshot = file(`step-${String(index).padStart(3, "0")}.png`);
  const shot = await page
    .screenshot({
      path: screenshot,
      mask: masked.map((m) => page.locator(m)),
      timeout: ctx.timeout,
    })
    .then(() => true)
    .catch(() => false);
  return {
    ...base,
    status: error === undefined ? "passed" : "failed",
    durationMs,
    ...(shot && { screenshot }),
    ...(error !== undefined && { error }),
  };
}
