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
/** The signed-in user, their orgs and the CSRF token (`GET /v1/me`). */
export type Me = Schema<"Me">;
/** A user as the API shows them. */
export type User = Schema<"User">;
/** An org with the caller's role and capabilities. */
export type Org = Schema<"Org">;
/** A role in an org: owner, admin, member or viewer. */
export type MemberRole = Schema<"MemberRole">;
/** Something a role may do in an org (backend/internal/rbac). */
export type Capability = Schema<"Capability">;
/** A member of an org with their role. */
export type Member = Schema<"Member">;
/** An open invite to an org. */
export type Invite = Schema<"Invite">;
/** One of the signed-in user's sessions. */
export type Session = Schema<"Session">;
/** Optional features the server has configured (`GET /v1/features`). */
export type Features = Schema<"Features">;
/** A repository connected to an org. */
export type Repo = Schema<"Repo">;
/** A GitHub account connected to an org. */
export type GitHubInstallation = Schema<"GitHubInstallation">;
/** A proposed august.yml for a repository. */
export type RepoSetup = Schema<"RepoSetup">;
/** A repository secret, without its value. */
export type Secret = Schema<"Secret">;
/** A runner token, without its secret. */
export type APIToken = Schema<"APIToken">;
/** A new runner token with its secret, which is shown once. */
export type CreatedAPIToken = Schema<"CreatedAPIToken">;
/** A run as lists show it. */
export type Run = Schema<"Run">;
/** One run with its phases and flow runs. */
export type RunDetail = Schema<"RunDetail">;
/** A phase of a run: its state, times and counts. */
export type RunPhase = Schema<"RunPhase">;
/** State of a phase in one run. */
export type PhaseStatus = Schema<"PhaseStatus">;
/** The name of a run phase. */
export type Phase = Schema<"Phase">;
/** A flow of a repository, with its versions' state and last result. */
export type Flow = Schema<"Flow">;

/** One version of a flow: its steps, script and coverage. */
export type FlowVersion = Schema<"FlowVersion">;

/** One flow played in a run. */
export type RunFlow = Schema<"RunFlow">;
/** What a run's event stream sends when the run changed. */
export type RunEvent = Schema<"RunEvent">;
/** One flow played in a run, step by step, with its recordings. */
export type RunFlowDetail = Schema<"RunFlowDetail">;
/** How one step of a flow went. */
export type StepResult = Schema<"StepResult">;
/** The element a step acts on. */
export type Target = Schema<"Target">;
/** A file a run uploaded. */
export type Artifact = Schema<"Artifact">;
/** What a person decided about a finding. */
export type FindingStatus = Schema<"FindingStatus">;
/** A finding with where it was found. */
export type InboxFinding = Schema<"InboxFinding">;
/** One finding with its evidence and history. */
export type FindingDetail = Schema<"FindingDetail">;
/** One run that had a finding. */
export type FindingOccurrence = Schema<"FindingOccurrence">;
/** Why later runs do not show a finding. */
export type FindingSuppression = Schema<"FindingSuppression">;
/** How far "not a bug" reaches. */
export type TriageScope = Schema<"TriageScope">;
/** A decision about findings. */
export type TriageFindings = Schema<"TriageFindings">;
/** The range a trends page covers. */
export type MetricsRange = Schema<"MetricsRange">;
/** How runs went over a range, and in each period of it. */
export type Metrics = Schema<"Metrics">;
/** How the runs of one period went. */
export type MetricsPoint = Schema<"MetricsPoint">;
/** A provider of AI models. */
export type ModelProvider = Schema<"ModelProvider">;
/** What a model costs, in USD per million tokens. */
export type ModelPrice = Schema<"ModelPrice">;
/** Whose AI models an org's runs use. */
export type ModelSettings = Schema<"ModelSettings">;
/** A choice of an org's own provider and models. */
export type PutModels = Schema<"PutModels">;
/** Whether one model works with August. */
export type ModelCheck = Schema<"ModelCheck">;
