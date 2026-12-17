/**
 * Self-healing (checklist 4.4, .docs/03-architecture/test-agent.md,
 * "Modes"): when a replayed interaction step's locator no longer matches
 * exactly one element, the model proposes a new target for the same
 * element, which is validated and verified by running the step. Assertions
 * are never healed: a missing element may be the bug the flow catches.
 */
import Anthropic from "@anthropic-ai/sdk";
import type { Page } from "playwright";
import { z } from "zod";

import {
  hideVars,
  isStepError,
  runStep,
  stepCode,
  type Step,
  type StepContext,
} from "../explore/steps";
import { AmbiguousTarget, Target } from "../explore/target";
import type { LLM } from "../llm/gateway";
import { observe, prompt, text, toolFor } from "../llm/model";

/** Model turns per failing step. */
export const MAX_HEAL_ATTEMPTS = 2;
const MAX_TOKENS = 4_000;

/** Actions whose target may be healed. */
const HEALABLE = new Set<Step["action"]>(["click", "fill", "select", "press"]);

const Retarget = z.object({ target: Target }).strict();
const GiveUp = z.object({ reason: z.string().min(1).max(500) }).strict();
const TOOLS = [
  toolFor("retarget", "The same element's target on the current page.", Retarget),
  toolFor("give_up", "The element is not on the page, or it is unclear which one it is.", GiveUp),
];
const PROMPT = prompt("heal");

/** A step whose target no longer matches is one healing may fix. */
export function healable(step: Step, err: unknown): boolean {
  return HEALABLE.has(step.action) && err instanceof AmbiguousTarget;
}

/** A healed step, or why healing failed. */
export type HealOutcome = { healed: Step } | { failed: string };

/**
 * Asks the model for a new target for step and runs the step with it.
 * Returns the step as run and recorded, or why it could not be healed
 * (the model gave up, its targets failed, or the LLM call failed).
 */
export async function heal(
  page: Page,
  step: Step,
  failure: string,
  llm: LLM,
  ctx: StepContext,
): Promise<HealOutcome> {
  if (step.action === "goto") return { failed: "a goto has no target" };
  const messages: Anthropic.MessageParam[] = [
    {
      role: "user",
      content: [
        text(
          `Failing step:\n${stepCode(step)}\n\nIt failed: ${failure}\n\n${await observe(page, ctx)}`,
        ),
      ],
    },
  ];
  for (let attempt = 0; attempt < MAX_HEAL_ATTEMPTS; attempt++) {
    let reply: Anthropic.Message;
    try {
      reply = await llm.message("heal", {
        system: PROMPT,
        tools: TOOLS,
        max_tokens: MAX_TOKENS,
        messages,
      });
    } catch (err) {
      if (err instanceof Anthropic.APIError)
        return { failed: `the model could not be asked: ${err.message}` };
      throw err;
    }
    messages.push({ role: "assistant", content: reply.content });
    const use = reply.content.find((b): b is Anthropic.ToolUseBlock => b.type === "tool_use");
    if (use === undefined || use.name === "give_up") {
      const why = GiveUp.safeParse(use?.input);
      return { failed: `the model gave up${why.success ? `: ${why.data.reason}` : ""}` };
    }
    const outcome = await tryTarget(page, step, use.input, ctx);
    if ("healed" in outcome) return outcome;
    messages.push({
      role: "user",
      content: [
        { type: "tool_result", tool_use_id: use.id, content: outcome.failed, is_error: true },
        text(await observe(page, ctx)),
      ],
    });
  }
  return { failed: `no working target after ${String(MAX_HEAL_ATTEMPTS)} attempts` };
}

/** Validates the model's proposed target and runs step with it. */
async function tryTarget(
  page: Page,
  step: Step,
  input: unknown,
  ctx: StepContext,
): Promise<HealOutcome> {
  const parsed = Retarget.safeParse(input);
  if (!parsed.success) return { failed: `invalid target: ${z.prettifyError(parsed.error)}` };
  try {
    return { healed: await runStep(page, { ...step, target: parsed.data.target } as Step, ctx) };
  } catch (err) {
    if (!isStepError(err)) throw err;
    return {
      failed: hideVars(`the step still failed: ${err.message.split("\n")[0] ?? ""}`, ctx.vars),
    };
  }
}
