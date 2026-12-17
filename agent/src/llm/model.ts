/**
 * Helpers for talking to the model, shared by exploring and healing: tool
 * definitions generated from the zod schemas that validate their input,
 * prompts loaded from versioned files, and the page as the model sees it.
 */
import { readFileSync } from "node:fs";

import type Anthropic from "@anthropic-ai/sdk";
import type { Page } from "playwright";
import { z } from "zod";

import { hideVars, type StepContext } from "../explore/steps";

/** Longest page snapshot sent to the model, in characters. */
const MAX_OBSERVATION = 12_000;

/** A tool whose input schema is generated from the zod schema that validates it. */
export function toolFor(name: string, description: string, schema: z.ZodType): Anthropic.Tool {
  const input: Record<string, unknown> = { ...z.toJSONSchema(schema) };
  delete input.$schema;
  return { name, description, input_schema: input as Anthropic.Tool.InputSchema };
}

/** A prompt from agent/src/llm/prompts/<name>.md (prompts are versioned files). */
export function prompt(name: string): string {
  return readFileSync(new URL(`prompts/${name}.md`, import.meta.url), "utf8");
}

/** A text block. */
export function text(t: string): Anthropic.TextBlockParam {
  return { type: "text", text: t };
}

/** The page as the model sees it: URL, title and accessibility snapshot, variable values hidden. */
export async function observe(
  page: Page,
  ctx: Pick<StepContext, "vars" | "timeout">,
): Promise<string> {
  const snapshot = await page
    .ariaSnapshot({ timeout: ctx.timeout })
    .catch((e: unknown) => `(no snapshot: ${String(e)})`);
  const body =
    snapshot.length > MAX_OBSERVATION
      ? `${snapshot.slice(0, MAX_OBSERVATION)}\n(snapshot truncated)`
      : snapshot;
  return hideVars(`URL: ${page.url()}\nTitle: ${await page.title()}\n\n${body}`, ctx.vars);
}
