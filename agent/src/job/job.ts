/**
 * One run's browser work, as the runner hands it to the agent's container
 * (checklist 4.9, .docs/03-architecture/test-agent.md, "Agent job"): replay
 * the approved flows, healing a step whose target no longer matches, then
 * explore for new flows. The runner writes the job as JSON, runs the agent
 * (`main.ts`) and reads `result.json` back with every artifact; it uploads
 * them and the reports, so the agent never talks to the control plane
 * except for model calls through the LLM gateway.
 *
 * Nothing here applies model output beyond the browser: healed versions and
 * explored flows are proposals for a person to review.
 */
import { rm } from "node:fs/promises";

import type { components } from "@august/shared";
import type { Browser } from "playwright";
import { z } from "zod";

import { explore, type FlowDraft, type Issue, type StopReason } from "../explore/explore";
import { hideVars, type Step, StepArgs } from "../explore/steps";
import type { LLM } from "../llm/gateway";
import {
  flowRunReport,
  healedVersion,
  type FlowRunReport,
  type HealedVersion,
  type ReplayFlow,
  runReport,
  type RunReport,
} from "../run/report";
import type { Artifact } from "../run/capture";
import { runFlow, type FlowRunResult } from "../run/run";

/** A step as the job carries it: checked against its action's arguments. */
const JobStep = z.custom<Step>((v) => {
  if (typeof v !== "object" || v === null || !("action" in v)) return false;
  const { action, ...args } = v;
  return (
    typeof action === "string" &&
    action in StepArgs &&
    StepArgs[action as keyof typeof StepArgs].safeParse(args).success
  );
}, "not a step the agent knows");

/** An approved flow version to replay (the contract's ReplayFlow). */
const JobFlow = z.object({
  flow_id: z.string(),
  version_id: z.string(),
  name: z.string(),
  slug: z.string(),
  smoke: z.boolean(),
  version: z.int(),
  steps: z.array(JobStep),
  /** Not used by the agent: impact mode chose the flows already. */
  coverage_files: z.array(z.string()).default([]),
}) satisfies z.ZodType<ReplayFlow>;

/** The job file. */
export const Job = z
  .object({
    /** The app's URL on the sandbox network. */
    base_url: z.url(),
    /** Where artifacts and result.json go. */
    out_dir: z.string().min(1),
    /** Test-user variables for {{name}}: values never reach the model. */
    vars: z.record(z.string(), z.string()).default({}),
    mask_selectors: z.array(z.string()).default([]),
    /** How long a step waits for its element; absent: the agent's default. */
    step_timeout_ms: z.int().min(100).max(120_000).optional(),
    /** How long the job may take; exploring, which comes last, stops itself in time to be saved. */
    time_limit_ms: z.int().min(1).optional(),
    /** The gateway, without its token (from the environment); absent: no model. */
    llm: z
      .object({
        api_url: z.url(),
        run_id: z.string().min(1),
        models: z.object({
          explore: z.string(),
          heal: z.string(),
          judge: z.string(),
          triage: z.string(),
        }),
      })
      .optional(),
    replay: z.array(JobFlow).default([]),
    /** Heal replay steps whose target no longer matches (needs llm). */
    heal: z.boolean().default(true),
    /** Record which sources each replay executed, for impact mode (4.5). */
    coverage: z.boolean().default(false),
    /** Explore for new flows (needs llm); absent: no exploring. */
    explore: z
      .object({ max_flows: z.int().min(1).max(50), known: z.array(z.string()).default([]) })
      .optional(),
  })
  .strict();
/** A parsed job. */
export type Job = z.infer<typeof Job>;

/** A file the agent wrote, relative to out_dir. */
export interface JobArtifact {
  kind: Artifact["kind"];
  path: string;
  content_type: string;
}

/** One replayed flow. */
export interface ReplayOutcome {
  flow_id: string;
  version_id: string;
  name: string;
  /** The flow run; each step's `screenshot` is a path relative to out_dir for the runner to swap for its artifact ID. */
  report?: FlowRunReport;
  /** Healing fixed a step and the flow then passed: a version for a person to review. */
  healed?: HealedVersion;
  /** With coverage on: the sources the replay executed, as source maps name them (the runner resolves them). */
  coverage?: string[];
  /** A failed flow replayed once more without healing: reproduce before report. */
  reproduction?: components["schemas"]["Reproduction"];
  artifacts: JobArtifact[];
  /** The agent could not run the flow (a browser crash): August's error, not the app's. */
  error?: string;
}

/** The recording of one draft: a flow run, but for its version's ID, which the control plane gives. */
export interface ExploreRun {
  report: RunReport;
  artifacts: JobArtifact[];
}

/** What exploring found. */
export interface ExploreOutcome {
  /** Flows to save as drafts: none replays until a person approves it. */
  drafts: FlowDraft[];
  /** How each draft went while it was explored, in the same order. */
  runs: ExploreRun[];
  /** Each issue's `screenshot` is a path relative to out_dir. */
  issues: Issue[];
  stop: StopReason;
  error?: string;
}

/** The result file. */
export interface JobResult {
  replays: ReplayOutcome[];
  explore?: ExploreOutcome;
}

/** What running a job needs besides the job. */
export interface JobDeps {
  browser: Browser;
  /** The gateway's client, when the job has llm. */
  llm?: LLM;
}

/** Runs a job: replays its flows (healing them) and explores. */
export async function runJob(job: Job, deps: JobDeps): Promise<JobResult> {
  const start = Date.now();
  const replays: ReplayOutcome[] = [];
  for (const [i, flow] of job.replay.entries()) {
    replays.push(await replay(job, deps, flow, `replay-${String(i + 1).padStart(3, "0")}`));
  }
  const result: JobResult = { replays };
  if (job.explore !== undefined && deps.llm !== undefined) {
    result.explore = await exploreApp(job, deps.llm, deps.browser, {
      ...job.explore,
      ...(job.time_limit_ms !== undefined && {
        timeLimitMs: Math.max(1, job.time_limit_ms - (Date.now() - start)),
      }),
    });
  }
  return result;
}

/** Replays one flow into out_dir/dir; a failure is replayed once more without healing. */
async function replay(
  job: Job,
  deps: JobDeps,
  flow: ReplayFlow,
  dir: string,
): Promise<ReplayOutcome> {
  const base = { flow_id: flow.flow_id, version_id: flow.version_id, name: flow.name };
  const heal = job.heal ? deps.llm : undefined;
  const run = (sub: string, withHeal: LLM | undefined, coverage = false) =>
    runFlow({
      browser: deps.browser,
      baseURL: job.base_url,
      steps: flow.steps,
      maskSelectors: job.mask_selectors,
      outDir: `${job.out_dir}/${sub}`,
      vars: job.vars,
      ...(job.step_timeout_ms !== undefined && { timeout: job.step_timeout_ms }),
      ...(withHeal && { heal: withHeal }),
      ...(coverage && { coverage }),
    });
  let r: FlowRunResult;
  try {
    r = await run(dir, heal, job.coverage);
  } catch (err) {
    return { ...base, artifacts: [], error: hideVars(errorText(err), job.vars) };
  }
  const out: ReplayOutcome = {
    ...base,
    report: flowRunReport(flow.version_id, r, shotPaths(job, r)),
    artifacts: jobArtifacts(job, r),
  };
  const healed = healedVersion(flow, r);
  if (healed !== undefined) out.healed = healed;
  if (r.coverage !== undefined) out.coverage = r.coverage;
  if (r.status === "failed") {
    // Only the verdict counts: the second run's artifacts are not kept.
    const again = `${dir}-again`;
    const second = await run(again, undefined).catch(() => undefined);
    await rm(`${job.out_dir}/${again}`, { recursive: true, force: true });
    out.reproduction = { attempts: 1, failures: second?.status === "passed" ? 0 : 1 };
  }
  return out;
}

/** path, a file in out_dir, relative to it. */
function rel(job: Job, path: string): string {
  return path.slice(job.out_dir.length + 1);
}

/** Each of r's screenshots, with its path relative to out_dir. */
function shotPaths(job: Job, r: FlowRunResult): Map<string, string> {
  return new Map(
    r.steps.flatMap((s) => (s.screenshot ? [[s.screenshot, rel(job, s.screenshot)]] : [])),
  );
}

/** r's artifacts as the result file lists them. */
function jobArtifacts(job: Job, r: FlowRunResult): JobArtifact[] {
  return r.artifacts.map((a) => ({
    kind: a.kind,
    path: rel(job, a.path),
    content_type: a.contentType,
  }));
}

/** Explores the app, recording each flow. */
async function exploreApp(
  job: Job,
  llm: LLM,
  browser: Browser,
  o: NonNullable<Job["explore"]> & { timeLimitMs?: number },
): Promise<ExploreOutcome> {
  try {
    const r = await explore({
      browser,
      baseURL: job.base_url,
      maskSelectors: job.mask_selectors,
      outDir: job.out_dir,
      llm,
      vars: job.vars,
      known: o.known,
      maxFlows: o.max_flows,
      ...(o.timeLimitMs !== undefined && { timeLimitMs: o.timeLimitMs }),
      ...(job.step_timeout_ms !== undefined && { timeout: job.step_timeout_ms }),
    });
    return {
      drafts: r.flows.map((f) => f.draft),
      runs: r.flows.map(({ run }) => ({
        report: runReport("explore", run, shotPaths(job, run)),
        artifacts: jobArtifacts(job, run),
      })),
      issues: r.issues.map(({ screenshot, ...issue }) => ({
        ...issue,
        ...(screenshot !== undefined && { screenshot: rel(job, screenshot) }),
      })),
      stop: r.stop,
      ...(r.error !== undefined && { error: r.error }),
    };
  } catch (err) {
    const error = hideVars(errorText(err), job.vars);
    return { drafts: [], runs: [], issues: [], stop: "llm_error", error };
  }
}

/** An error's first line. */
function errorText(err: unknown): string {
  const m = err instanceof Error ? err.message : String(err);
  return (m.split("\n")[0] ?? "").slice(0, 2000);
}
