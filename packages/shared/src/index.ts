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
