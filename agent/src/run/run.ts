/**
 * Flow execution (checklist 4.3, .docs/03-architecture/test-agent.md,
 * "Capture"): runs a flow's recorded steps in a fresh, recorded browser
 * context (capture.ts), with a screenshot and the time of each step. No
 * model is involved.
 *
 * With coverage on, the run also reports which of the app's sources its
 * scripts executed (coverage.ts), for impact mode (4.5).
 */
import { join } from "node:path";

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
import {
  type Artifact,
  type Capture,
  capture,
  type Captured,
  type CaptureOptions,
} from "./capture";
import { startCoverage, stopCoverage } from "./coverage";
import { heal, healable } from "./heal";

/** What running a flow needs. */
export interface RunOptions
  extends Omit<CaptureOptions, "vars" | "timeout">, Partial<Pick<StepContext, "vars" | "timeout">> {
  steps: readonly Step[];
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

/** The path of step index's screenshot in dir. */
export function stepShot(dir: string, index: number): string {
  return join(dir, `step-${String(index).padStart(3, "0")}.png`);
}

/** The flow run made of steps, recorded by captured. */
export function flowRunOf(
  steps: StepResult[],
  captured: Pick<Captured<unknown>, "durationMs" | "recordings">,
): FlowRunResult {
  return {
    status: steps.every((s) => s.status === "passed") ? "passed" : "failed",
    durationMs: captured.durationMs,
    steps,
    artifacts: [
      ...captured.recordings,
      ...steps.flatMap((s): Artifact[] =>
        s.screenshot ? [{ kind: "screenshot", path: s.screenshot, contentType: "image/png" }] : [],
      ),
    ],
  };
}

/** Runs a flow's steps with full capture; a failed step skips the rest. */
export async function runFlow(o: RunOptions): Promise<FlowRunResult> {
  const ctx: StepContext = { baseURL: o.baseURL, vars: o.vars ?? {}, timeout: o.timeout ?? 10_000 };
  const captured = await capture({ ...o, ...ctx }, async (c) => {
    const r: Running = { c, ctx, outDir: o.outDir, heal: o.heal, results: [], steps: [] };
    // Coverage is a by-product: failing to record it never fails the flow.
    const covering = o.coverage === true && (await startCoverage(c.page).catch(() => false));
    for (const step of o.steps) await runOne(r, step);
    const coverage = covering
      ? await stopCoverage(c.page, new URL(o.baseURL).origin).catch(() => undefined)
      : undefined;
    return { ...r, coverage };
  });
  const { results, steps, coverage } = captured.value;
  const healed = results.some((s) => s.healedFrom !== undefined);
  return {
    ...flowRunOf(results, captured),
    ...(healed && { healed: steps }),
    ...(coverage !== undefined && { coverage }),
  };
}

/** A flow run in progress. */
interface Running {
  c: Capture;
  ctx: StepContext;
  outDir: string;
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
  const screenshot = stepShot(r.outDir, index);
  const shot = await r.c.shoot(screenshot);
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
    await runStep(r.c.page, step, r.ctx);
    return { ran: step };
  } catch (err) {
    if (!isStepError(err)) throw err;
    const error = hideVars(err.message.split("\n")[0] ?? "", r.ctx.vars);
    if (r.heal === undefined || !healable(step, err) || !("target" in step))
      return { ran: step, error };
    const h = await heal(r.c.page, step, error, r.heal, r.ctx);
    if ("healed" in h) return { ran: h.healed, healedFrom: step.target };
    return { ran: step, error: `${error}; healing failed: ${h.failed}` };
  }
}
