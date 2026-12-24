/**
 * The explore loop (checklist 4.2, .docs/03-architecture/test-agent.md,
 * "Explore loop"): observe the page, let the model pick the next step from
 * a fixed tool set, validate it, run it with Playwright, and record it.
 * Each conversation records one flow; exploring stops when the model has
 * nothing new to record, a cap is reached, or the run's time or LLM budget is
 * spent, always returning what was recorded so far. Each flow is captured while it
 * is explored, so a person reviewing the draft sees what the model saw.
 */
import { mkdir, rm } from "node:fs/promises";
import { join } from "node:path";

import Anthropic from "@anthropic-ai/sdk";
import type { Severity } from "@august/shared";
import { z } from "zod";

import type { Traffic } from "../api/traffic";
import type { LLM } from "../llm/gateway";
import { observe, prompt, text, toolFor } from "../llm/model";
import { type Capture, capture, type CaptureOptions } from "../run/capture";
import { flowRunOf, type FlowRunResult, type StepResult, stepShot } from "../run/run";
import { GraphBuilder, globRe, pageKey, type FlowGraph } from "./graph";
import {
  type Action,
  flowScript,
  hideVars,
  isStepError,
  runStep,
  type Step,
  StepArgs,
  stepCode,
  type StepContext,
} from "./steps";

/** Most model turns (steps) per flow, from the design doc. */
export const MAX_STEPS = 40;
/** Most flows per explore run, from the design doc. */
export const MAX_FLOWS = 8;
const MAX_TOKENS = 8_000;

/** Every severity, as a record so a severity added to the contract fails to compile here. */
const SEVERITY: Record<Severity, true> = {
  critical: true,
  high: true,
  medium: true,
  low: true,
  info: true,
};
const SEVERITIES = Object.keys(SEVERITY) as [Severity, ...Severity[]];

/** Tools that end or annotate a flow rather than act on the page. */
const ControlArgs = {
  finish_flow: z
    .object({
      name: z.string().min(1).max(100).describe('A short name, e.g. "Create a project".'),
      description: z.string().min(1).max(500).describe("One sentence on what the flow proves."),
    })
    .strict(),
  report_issue: z
    .object({
      title: z.string().min(1).max(200),
      severity: z.enum(SEVERITIES),
      detail: z
        .string()
        .min(1)
        .max(2000)
        .describe("What you did, what you expected, and what you saw."),
    })
    .strict(),
} as const;

const DESCRIPTIONS: Record<Action | keyof typeof ControlArgs, string> = {
  goto: "Open a page of the app.",
  click: "Click an element.",
  fill: "Replace the text in an input.",
  select: "Choose an option in a select.",
  press: "Press a key while an element has focus.",
  assert_visible: "Check that an element is visible.",
  assert_text: "Check that an element's text contains some text.",
  wait_for: "Wait until an element is visible.",
  finish_flow: "Record the steps so far as a flow and end this conversation.",
  report_issue: "Report a bug you found in the app.",
};

const ARGS = { ...StepArgs, ...ControlArgs };
type ToolName = keyof typeof ARGS;

/** The tool definitions sent with every request, generated from the zod schemas. */
export const TOOLS: Anthropic.Tool[] = (Object.keys(ARGS) as ToolName[]).map((name) =>
  toolFor(name, DESCRIPTIONS[name], ARGS[name]),
);

/** How often a flow without an assertion is sent back; a model that cannot add one still shows what it did. */
const MAX_UNPROVEN = 2;

const PROMPT = prompt("explore");

/** A recorded flow, pending review (status draft). */
export interface FlowDraft {
  name: string;
  description: string;
  steps: Step[];
  /** The flow as a Playwright Test file. */
  script: string;
}

/** A recorded flow and how it went, step by step, while it was explored. */
export interface Explored {
  draft: FlowDraft;
  run: FlowRunResult;
}

/** A bug the model reported. */
export interface Issue {
  title: string;
  severity: Severity;
  detail: string;
  /** Where it was seen. */
  url: string;
  /** The steps that led there. */
  steps: Step[];
  /** The page as the model reported it. */
  screenshot?: string;
}

/** Why exploring stopped. */
export type StopReason = "done" | "flow_cap" | "time" | "budget" | "llm_error";

/** What exploring found. */
export interface ExploreResult {
  flows: Explored[];
  issues: Issue[];
  graph: FlowGraph;
  stop: StopReason;
  /** The error behind llm_error. */
  error?: string;
}

/** What exploring needs. */
export interface ExploreOptions
  extends Omit<CaptureOptions, "vars" | "timeout">, Partial<Pick<StepContext, "vars" | "timeout">> {
  llm: LLM;
  /** Names of flows that already exist, so none is recorded twice. */
  known?: string[];
  maxSteps?: number;
  maxFlows?: number;
  /** Paths left alone (august.yml flows.explore.ignore_paths); "**" matches anything. */
  ignorePaths?: readonly string[];
  /** Records what the pages ask the backend. */
  traffic?: Traffic;
  /** Told what exploring found so far, after each flow. */
  onFlow?: (soFar: ExploreResult) => Promise<void>;
  /** Exploring stops by itself after this long, a model call under way included. */
  timeLimitMs?: number;
}

/** Explores the app and returns the flows, issues and graph it found. */
export async function explore(o: ExploreOptions): Promise<ExploreResult> {
  const ctx: StepContext = {
    baseURL: o.baseURL,
    vars: o.vars ?? {},
    timeout: o.timeout ?? 5_000,
    lenient: true,
  };
  const s: Session = { o, ctx, graph: new GraphBuilder(), flows: [], issues: [] };
  if (o.timeLimitMs !== undefined) s.timeUp = AbortSignal.timeout(o.timeLimitMs);
  await mkdir(o.outDir, { recursive: true });
  const maxFlows = o.maxFlows ?? MAX_FLOWS;
  let stop: StopReason = "flow_cap";
  let error: string | undefined;
  const found = (): ExploreResult => ({
    flows: s.flows,
    issues: s.issues,
    graph: s.graph.graph(),
    stop,
    ...(error && { error }),
  });
  try {
    for (let i = 0; i < maxFlows; i++) {
      const end = await exploreFlow(s, i + 1);
      await o.onFlow?.(found());
      if (end === "done") {
        stop = "done";
        break;
      }
      if (s.timeUp?.aborted) {
        stop = "time";
        break;
      }
    }
  } catch (err) {
    if (!(err instanceof Anthropic.APIError)) throw err;
    stop = err instanceof Anthropic.PermissionDeniedError ? "budget" : "llm_error";
    error = err.message;
  }
  return found();
}

/** State shared by one explore run's flows. */
interface Session {
  o: ExploreOptions;
  ctx: StepContext;
  graph: GraphBuilder;
  flows: Explored[];
  issues: Issue[];
  /** Fires when exploring must stop. */
  timeUp?: AbortSignal;
}

/** One flow's conversation. */
interface Flow {
  c: Capture;
  /** Where the flow is recorded. */
  dir: string;
  messages: Anthropic.MessageParam[];
  /** Opening the app, which happens before the model's first step. */
  opening: Taken;
  steps: Taken[];
  /** How often finish_flow came without an assertion at the end. */
  unproven: number;
  /** Set by finish_flow. */
  named?: Pick<FlowDraft, "name" | "description">;
}

/** A step that worked, as recorded, and how it went. */
interface Taken {
  step: Step;
  result: StepResult;
}

/**
 * Records at most one flow, the nth, in a fresh conversation and a fresh
 * browser context: replay starts signed out too. Returns "done" when the
 * model has nothing new to record, "next" otherwise. A flow cut off by a cap
 * is kept under a name that says so: its recording shows what was tried.
 * One the model gave up on is dropped with its recording.
 */
async function exploreFlow(s: Session, n: number): Promise<"done" | "next"> {
  const dir = join(s.o.outDir, `explore-${String(n).padStart(3, "0")}`);
  let kept = false;
  try {
    const captured = await capture({ ...s.o, ...s.ctx, outDir: dir }, (c) => converse(s, c, dir));
    const { f, end } = captured.value;
    if (end === "cut" && f.steps.length > 0) {
      f.named ??= {
        name: `Unfinished flow ${String(n)}`,
        description: `Exploring was cut off after ${String(f.steps.length)} steps, so this flow may stop short of a result.`,
      };
    }
    if (f.named !== undefined) {
      const taken = fromStart(f);
      const steps = taken.map((t) => t.step);
      s.flows.push({
        draft: { ...f.named, steps, script: flowScript(f.named.name, steps) },
        run: flowRunOf(
          taken.map((t, i) => ({ ...t.result, index: i + 1 })),
          captured,
        ),
      });
      kept = true;
    }
    return end === "done" ? "done" : "next";
  } finally {
    if (!kept) await rm(dir, { recursive: true, force: true });
  }
}

/** One flow's conversation, up to its end: "cut" when a cap ended it before the model did. */
async function converse(
  s: Session,
  c: Capture,
  dir: string,
): Promise<{ f: Flow; end: "done" | "next" | "cut" }> {
  s.o.traffic?.watch(c.page);
  const path = new URL(s.ctx.baseURL).pathname;
  const opening = await take(s, c, dir, 0, { action: "goto", url: path });
  const f: Flow = {
    c,
    dir,
    messages: [{ role: "user", content: [text(await observe(c.page, s.ctx))] }],
    opening,
    steps: [],
    unproven: 0,
  };
  for (let turn = 0; turn < (s.o.maxSteps ?? MAX_STEPS) && f.named === undefined; turn++) {
    const reply = await nextTurn(s, f);
    if (reply === undefined) break;
    f.messages.push({ role: "assistant", content: reply.content });
    const uses = reply.content.filter((b): b is Anthropic.ToolUseBlock => b.type === "tool_use");
    if (uses.length === 0)
      return { f, end: reply.stop_reason === "end_turn" && f.steps.length === 0 ? "done" : "next" };
    const results: Anthropic.ToolResultBlockParam[] = [];
    for (const use of uses) {
      // The steps after one that failed were meant for a page that never came.
      const failed = results.at(-1)?.is_error === true;
      results.push(failed ? NOT_RUN(use.id) : await runTool(s, f, use));
    }
    f.messages.push({ role: "user", content: [...results, text(await observe(c.page, s.ctx))] });
  }
  return { f, end: f.named === undefined ? "cut" : "next" };
}

/** The result of a tool call after one that failed in the same reply. */
const NOT_RUN = (id: string): Anthropic.ToolResultBlockParam => ({
  type: "tool_result",
  tool_use_id: id,
  content: "not run: the step before it failed",
  is_error: true,
});

/** The model's next turn in f; undefined when exploring's time is up. */
async function nextTurn(s: Session, f: Flow): Promise<Anthropic.Message | undefined> {
  if (s.timeUp?.aborted) return undefined;
  try {
    return await s.o.llm.message(
      "explore",
      {
        system: [{ type: "text", text: systemPrompt(s), cache_control: { type: "ephemeral" } }],
        tools: TOOLS,
        max_tokens: MAX_TOKENS,
        messages: withCacheBreakpoint(f.messages),
      },
      s.timeUp,
    );
  } catch (err) {
    if (err instanceof Anthropic.APIUserAbortError) return undefined;
    throw err;
  }
}

/** The system prompt with this run's origin, variables and known flows. */
function systemPrompt(s: Session): string {
  const names = Object.keys(s.ctx.vars);
  const known = [...(s.o.known ?? []), ...s.flows.map((f) => f.draft.name)];
  return PROMPT.replace("{{origin}}", new URL(s.ctx.baseURL).origin)
    .replace(
      "{{vars}}",
      names.length ? names.map((n) => `{{${n}}}`).join(", ") : "none are configured",
    )
    .replace(
      "{{known_flows}}",
      known.length ? known.map((n) => JSON.stringify(n)).join(", ") : "none yet",
    );
}

/**
 * The conversation with a cache breakpoint on its last block only, so each
 * request reuses the cached prefix of the one before it. The stored
 * conversation stays unchanged (append-only).
 */
function withCacheBreakpoint(messages: Anthropic.MessageParam[]): Anthropic.MessageParam[] {
  const last = messages.at(-1);
  if (last?.role !== "user" || typeof last.content === "string") return messages;
  const blocks: Anthropic.ContentBlockParam[] = last.content.map((b, i) =>
    i === last.content.length - 1 && b.type === "text"
      ? { ...b, cache_control: { type: "ephemeral" } }
      : b,
  );
  return [...messages.slice(0, -1), { role: "user", content: blocks }];
}

/** t with every variable's value replaced by its {{name}}. */
function redact(s: Session, t: string): string {
  return hideVars(t, s.ctx.vars);
}

/** Validates and runs one tool call, returning its result for the model. */
async function runTool(
  s: Session,
  f: Flow,
  use: Anthropic.ToolUseBlock,
): Promise<Anthropic.ToolResultBlockParam> {
  const result = (content: string, isError = false): Anthropic.ToolResultBlockParam => ({
    type: "tool_result",
    tool_use_id: use.id,
    content: redact(s, content),
    ...(isError && { is_error: true }),
  });
  if (!(use.name in ARGS)) return result(`unknown tool ${use.name}`, true);
  const name = use.name as ToolName;
  const parsed = ARGS[name].safeParse(use.input);
  if (!parsed.success) return result(`invalid arguments: ${z.prettifyError(parsed.error)}`, true);
  if (f.named !== undefined) return result("the flow is already finished", true);

  if (name === "finish_flow") {
    const args = parsed.data as z.infer<typeof ControlArgs.finish_flow>;
    if (f.steps.length === 0) return result("the flow has no steps yet", true);
    if (!f.steps.at(-1)?.step.action.startsWith("assert_") && f.unproven++ < MAX_UNPROVEN)
      return result(
        "not finished: end with assert_visible or assert_text on something that is there only because the flow worked",
        true,
      );
    f.named = args;
    return result(`recorded "${args.name}" with ${String(f.steps.length)} steps`);
  }
  if (name === "report_issue") {
    const args = parsed.data as z.infer<typeof ControlArgs.report_issue>;
    const screenshot = join(
      s.o.outDir,
      `issue-${String(s.issues.length + 1).padStart(3, "0")}.png`,
    );
    const shot = await f.c.shoot(screenshot);
    s.issues.push({
      ...args,
      url: f.c.page.url(),
      steps: fromStart(f).map((t) => t.step),
      ...(shot && { screenshot }),
    });
    return result("reported");
  }
  const step = { action: name, ...parsed.data } as Step;
  if (step.action === "goto" && URL.canParse(step.url, s.ctx.baseURL)) {
    const path = pageKey(new URL(step.url, s.ctx.baseURL).href);
    if (s.o.ignorePaths?.some((p) => globRe(p).test(path)))
      return result(`${path} must be left alone`, true);
  }
  return act(s, f, step, result);
}

/**
 * f's steps as they run in a fresh browser, which starts on a blank page:
 * opening the app comes first, unless the model's first step did that.
 */
function fromStart(f: Flow): Taken[] {
  return f.steps[0]?.step.action === "goto" ? f.steps : [f.opening, ...f.steps];
}

/** Runs step, the flow's nth after the opening, and takes its screenshot. */
async function take(s: Session, c: Capture, dir: string, n: number, step: Step): Promise<Taken> {
  const start = Date.now();
  const recorded = await runStep(c.page, step, s.ctx);
  const durationMs = Date.now() - start;
  const screenshot = stepShot(dir, n);
  const shot = await c.shoot(screenshot);
  return {
    step: recorded,
    result: {
      index: n,
      action: recorded.action,
      code: stepCode(recorded),
      status: "passed",
      durationMs,
      ...(shot && { screenshot }),
    },
  };
}

/** Runs one step and records it and its graph edge when it succeeds. */
async function act(
  s: Session,
  f: Flow,
  step: Step,
  result: (content: string, isError?: boolean) => Anthropic.ToolResultBlockParam,
): Promise<Anthropic.ToolResultBlockParam> {
  const { page } = f.c;
  const from = pageKey(page.url());
  try {
    const taken = await take(s, f.c, f.dir, f.steps.length + 1, step);
    f.steps.push(taken);
    s.graph.add(from, pageKey(page.url()), taken.result.code);
    return result("ok");
  } catch (err) {
    if (isStepError(err)) {
      return result(`step failed: ${err.message.split("\n")[0] ?? ""}`, true);
    }
    throw err;
  }
}
