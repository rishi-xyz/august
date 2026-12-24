/**
 * What a replayed flow sends the control plane (checklist 4.4,
 * .docs/03-architecture/api.md, "Flows"): the flow run, step by step, and,
 * when healing fixed a step, the healed steps as a new version for review.
 * The bodies are the contract's types (api/openapi.yaml), so a drift fails
 * `tsc`.
 */
import type { components } from "@august/shared";

import { flowScript } from "../explore/steps";
import type { FlowRunResult } from "./run";

type Schemas = components["schemas"];
/** An approved flow to replay, as the control plane lists it (`GET …/flows`). */
export type ReplayFlow = Schemas["ReplayFlow"];
/** The body of `POST …/flow-runs`. */
export type FlowRunReport = Schemas["FlowRunReport"];
/** The body of `POST …/flow-versions/{version}/healed`. */
export type HealedVersion = Schemas["HealedVersion"];

/** How a flow ran, before the version it is a run of is known. */
export type RunReport = Omit<FlowRunReport, "flow_version_id">;

/** The contract's cap on a step's error. */
const MAX_ERROR = 5000;

/**
 * The flow run report for result, a run of version versionId. screenshots
 * maps each uploaded screenshot's path to its artifact ID; a screenshot
 * that was not uploaded is left out. A run that healed a step is a heal run.
 * coverageFiles are result.coverage resolved to repository files (the
 * runner's impact.Resolve); a passed replay's become the version's coverage.
 */
export function flowRunReport(
  versionId: string,
  result: FlowRunResult,
  screenshots: ReadonlyMap<string, string>,
  coverageFiles?: readonly string[],
): FlowRunReport {
  return {
    ...(coverageFiles !== undefined && { coverage_files: [...coverageFiles] }),
    flow_version_id: versionId,
    ...runReport(result.healed === undefined ? "replay" : "heal", result, screenshots),
  };
}

/** How result went, step by step, as a run in mode; screenshots as in {@link flowRunReport}. */
export function runReport(
  mode: FlowRunReport["mode"],
  result: FlowRunResult,
  screenshots: ReadonlyMap<string, string>,
): RunReport {
  return {
    mode,
    status: result.status,
    duration_ms: result.durationMs,
    steps: result.steps.map((s) => {
      const shot = s.screenshot === undefined ? undefined : screenshots.get(s.screenshot);
      return {
        action: s.action,
        code: s.code,
        status: s.status,
        duration_ms: s.durationMs,
        ...(s.error !== undefined && { error: s.error.slice(0, MAX_ERROR) }),
        ...(shot !== undefined && { screenshot: shot }),
        ...(s.healedFrom !== undefined && { healed_from: s.healedFrom }),
      };
    }),
  };
}

/**
 * The healed version of flow that result proposes: only when healing fixed
 * a step and the whole flow then passed, so every proposed step was verified.
 */
export function healedVersion(flow: ReplayFlow, result: FlowRunResult): HealedVersion | undefined {
  if (result.healed === undefined || result.status !== "passed") return undefined;
  return { steps: result.healed, script: flowScript(flow.name, result.healed) };
}
