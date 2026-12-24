/**
 * One run's browser work, as the runner hands it to the agent's container
 * (checklist 4.9, .docs/03-architecture/test-agent.md, "Agent job"): replay
 * the approved flows, healing a step whose target no longer matches, then
 * try every control (the crawl), explore for new flows, and last check the
 * backend with what the pages asked of it, since that may stop the app. The runner writes the job as JSON, runs the agent
 * (`main.ts`) and reads `result.json` back with every artifact; it uploads
 * them and the reports, so the agent never talks to the control plane
 * except for model calls through the LLM gateway.
 *
 * Nothing here applies model output beyond the browser: healed versions and
 * explored flows are proposals for a person to review.
 */
import { rm } from "node:fs/promises";
import { join } from "node:path";

import type { components } from "@august/shared";
import type { Browser } from "playwright";
import { z } from "zod";

import { type ApiResult, checkApi } from "../api/check";
import { Traffic } from "../api/traffic";
import { crawl, type CrawlIssue, type CrawlResult } from "../crawl/crawl";
import {
  explore,
  type ExploreResult,
  type FlowDraft,
  type Issue,
  type StopReason,
} from "../explore/explore";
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
    /** How long the job may take; crawling and exploring, which come last, stop themselves in time to be saved. */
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
    /** Try every control the app shows; no model needed. */
    crawl: z.boolean().default(false),
    /** Check the backend with what crawling and exploring made the pages ask of it. */
    api: z.boolean().default(false),
    /** Explore for new flows (needs llm); absent: no exploring. */
    explore: z
      .object({ max_flows: z.int().min(1).max(50), known: z.array(z.string()).default([]) })
      .optional(),
    /** Paths crawling and exploring leave alone. */
    ignore_paths: z.array(z.string()).default([]),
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
  /** What trying every control found; an issue's `screenshot` is a path relative to out_dir. */
  crawl?: CrawlResult;
  /** What checking the backend found. */
  api?: ApiResult;
  explore?: ExploreOutcome;
}

/** What running a job needs besides the job. */
export interface JobDeps {
  browser: Browser;
  /** The gateway's client, when the job has llm. */
  llm?: LLM;
  /** Saves the result so far, after each part: a job that is killed keeps what it did. */
  save?: (soFar: JobResult) => Promise<void>;
}

/** Crawling's share of the time left when exploring comes after it. */
const CRAWL_SHARE = 0.4;
/** What crawling and exploring may take of the time left when the backend is checked after them. */
const BEFORE_API = 0.85;

/** Runs a job: replays its flows (healing them), tries every control and explores. */
export async function runJob(job: Job, deps: JobDeps): Promise<JobResult> {
  const start = Date.now();
  const replays: ReplayOutcome[] = [];
  for (const [i, flow] of job.replay.entries()) {
    replays.push(await replay(job, deps, flow, `replay-${String(i + 1).padStart(3, "0")}`));
  }
  const result: JobResult = { replays };
  await deps.save?.(result);
  /** The time limit of a part that may take share of what is left. */
  const left = () => (job.time_limit_ms ?? Infinity) - (Date.now() - start);
  const limit = (share: number) =>
    job.time_limit_ms === undefined ? {} : { timeLimitMs: Math.max(1, left() * share) };
  const { llm } = deps;
  const exploring = llm !== undefined && job.explore !== undefined;
  const pages = job.api ? BEFORE_API : 1;
  const traffic = new Traffic(job.base_url);
  if (job.crawl) {
    result.crawl = await crawlApp(job, deps.browser, {
      traffic,
      ...limit(exploring ? CRAWL_SHARE : pages),
    });
    await deps.save?.(result);
  }
  if (llm !== undefined && job.explore !== undefined) {
    const o = { ...job.explore, traffic, ...limit(pages) };
    result.explore = await exploreApp(job, llm, deps.browser, o, async (soFar) => {
      result.explore = soFar;
      await deps.save?.(result);
    });
    await deps.save?.(result);
    if (await checkDrafts(job, deps.browser, result.explore, left)) await deps.save?.(result);
  }
  if (job.api) {
    const o = { traffic, baseURL: job.base_url, vars: job.vars, ignorePaths: job.ignore_paths };
    result.api = await checkApi({ ...o, ...limit(1) });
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

/** What a crawl and an exploration are both told about the app. */
function appOptions(job: Job, browser: Browser) {
  return {
    browser,
    baseURL: job.base_url,
    maskSelectors: job.mask_selectors,
    outDir: job.out_dir,
    vars: job.vars,
    ignorePaths: job.ignore_paths,
    ...(job.step_timeout_ms !== undefined && { timeout: job.step_timeout_ms }),
  };
}

/** issue with its screenshot relative to out_dir. */
function jobIssue<T extends Issue>(job: Job, { screenshot, ...issue }: T) {
  return { ...issue, ...(screenshot !== undefined && { screenshot: rel(job, screenshot) }) };
}

/** Tries every control of the app. */
async function crawlApp(
  job: Job,
  browser: Browser,
  more: { timeLimitMs?: number; traffic: Traffic },
): Promise<CrawlResult> {
  try {
    const r = await crawl({ ...appOptions(job, browser), ...more });
    return { ...r, issues: r.issues.map((i): CrawlIssue => jobIssue(job, i)) };
  } catch (err) {
    const error = hideVars(errorText(err), job.vars);
    return { controls: [], pages: [], issues: [], stop: "done", error };
  }
}

/** Explores the app, recording each flow; onFlow is told what was found after each one. */
async function exploreApp(
  job: Job,
  llm: LLM,
  browser: Browser,
  o: NonNullable<Job["explore"]> & { timeLimitMs?: number; traffic: Traffic },
  onFlow: (soFar: ExploreOutcome) => Promise<void>,
): Promise<ExploreOutcome> {
  try {
    const r = await explore({
      ...appOptions(job, browser),
      llm,
      traffic: o.traffic,
      onFlow: (soFar) => onFlow(exploreOutcome(job, soFar)),
      known: o.known,
      maxFlows: o.max_flows,
      ...(o.timeLimitMs !== undefined && { timeLimitMs: o.timeLimitMs }),
    });
    return exploreOutcome(job, r);
  } catch (err) {
    const error = hideVars(errorText(err), job.vars);
    return { drafts: [], runs: [], issues: [], stop: "llm_error", error };
  }
}

/** The time a draft's second run may take; with less left it is not started. */
const CHECK_MS = 60_000;

/**
 * Replays each draft once, as an approved flow is: one that checks a value
 * the app made up for that visit works while exploring and never again. The
 * draft says so to the person who reviews it. Returns whether one did not.
 */
async function checkDrafts(
  job: Job,
  browser: Browser,
  e: ExploreOutcome,
  left: () => number,
): Promise<boolean> {
  let changed = false;
  for (const d of e.drafts) {
    if (left() < CHECK_MS) break;
    const outDir = join(job.out_dir, "draft-check");
    const o = { ...appOptions(job, browser), steps: d.steps, outDir };
    const r = await runFlow(o).catch(() => undefined);
    await rm(outDir, { recursive: true, force: true });
    if (r?.status !== "failed") continue;
    const step = r.steps.findIndex((s) => s.status === "failed") + 1;
    d.description += ` Careful: this flow did not work when August replayed it a second time, at step ${String(step)}. It may check something that changes on every visit, or need a fresh start.`;
    changed = true;
  }
  return changed;
}

/** What exploring found, as the result file holds it. */
function exploreOutcome(job: Job, r: ExploreResult): ExploreOutcome {
  return {
    drafts: r.flows.map((f) => f.draft),
    runs: r.flows.map(({ run }) => ({
      report: runReport("explore", run, shotPaths(job, run)),
      artifacts: jobArtifacts(job, run),
    })),
    issues: r.issues.map((i) => jobIssue(job, i)),
    stop: r.stop,
    ...(r.error !== undefined && { error: r.error }),
  };
}

/** An error's first line. */
function errorText(err: unknown): string {
  const m = err instanceof Error ? err.message : String(err);
  return (m.split("\n")[0] ?? "").slice(0, 2000);
}
