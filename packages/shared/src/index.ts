/**
 * Types shared by the web app and the agent, generated from api/openapi.yaml
 * (rule R2: one contract, generated everywhere). Regenerate with `make gen`.
 */
import type { components } from "./api/schema";

export type { components, paths } from "./api/schema";

/** Shorthand for a schema in the OpenAPI components section. */
type Schema<K extends keyof components["schemas"]> = components["schemas"][K];

/** A normalized finding produced by any run phase. */
export type Finding = Schema<"Finding">;
/** Run lifecycle state. */
export type RunStatus = Schema<"RunStatus">;
/** Kind of finding: blocker, bug, security, flaky, quality, info. */
export type FindingKind = Schema<"FindingKind">;
/** Finding severity, critical to info. */
export type Severity = Schema<"Severity">;
/** RFC 9457 problem details returned by every error response. */
export type Problem = Schema<"Problem">;
/** What an artifact is: screenshot, video, trace, log, har, sarif or report. */
export type ArtifactKind = Schema<"ArtifactKind">;
