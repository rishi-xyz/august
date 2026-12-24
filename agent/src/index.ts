/**
 * Public entry of the August test agent (Apache-2.0). The agent runs in its own
 * container inside the run sandbox and drives a headless browser against the
 * app under test. Built so far: the LLM gateway client (4.1), exploration
 * (4.2), flow runs with capture (4.3), replay with self-healing plus the
 * bodies it sends the control plane (4.4), and per-run browser coverage for
 * impact mode (4.5, `runFlow({ coverage: true })`).
 */
export {
  LOCATOR_PREFERENCE,
  pickBestLocator,
  type LocatorCandidate,
  type LocatorKind,
} from "./locator/strategy";
export {
  gatewayLLM,
  type GatewayOptions,
  type LLM,
  type MessageParams,
  type Models,
  type Purpose,
} from "./llm/gateway";
export {
  checkApi,
  type ApiIssue,
  type ApiOptions,
  type ApiResult,
  type RouteResult,
} from "./api/check";
export { Traffic } from "./api/traffic";
export {
  crawl,
  MAX_CONTROLS,
  type ControlOutcome,
  type ControlResult,
  type CrawlIssue,
  type CrawlOptions,
  type CrawlResult,
  type CrawlStop,
} from "./crawl/crawl";
export {
  explore,
  MAX_FLOWS,
  MAX_STEPS,
  type Explored,
  type ExploreOptions,
  type ExploreResult,
  type FlowDraft,
  type Issue,
  type StopReason,
} from "./explore/explore";
export { pageKey, type Edge, type FlowGraph } from "./explore/graph";
export { flowScript, runStep, type Step, type StepContext } from "./explore/steps";
export { type Target } from "./explore/target";
export { blurScript, type Artifact } from "./run/capture";
export {
  runFlow,
  type FlowRunResult,
  type RunOptions,
  type StepResult,
  type StepStatus,
} from "./run/run";
export {
  flowRunReport,
  healedVersion,
  type FlowRunReport,
  type HealedVersion,
  type ReplayFlow,
} from "./run/report";
