/**
 * Every dashboard route, in one place (R2). Top-level names here are reserved
 * org slugs in backend/internal/org (reservedSlugs), because orgs live at `/[org]`.
 */

/** Sign in: email link or GitHub. */
export const loginPath = "/login";

/** Sign up: the same flows as sign in, worded for a first visit. */
export const signupPath = "/signup";

/** Lands a signed-in user in an org, or on org creation when they have none. */
export const appHomePath = "/app";

/** Create an org. */
export const newOrgPath = "/orgs/new";

/** Where the sign-in email links (`#token=…`); set by the API (auth.magicLinkURL). */
export const verifyPath = "/auth/verify";

/** Where invite emails link (`#token=…`); set by the API (invite emails). */
export const acceptInvitePath = "/invites/accept";

/** Query parameter that carries the page to return to after sign-in. */
export const returnToParam = "return_to";

/** The first-run checklist, below an org; a new org lands there. */
export const onboardingSegment = "onboarding";

/** A repository's secrets, below `/[org]/repos/[repo]`. */
export const repoSecretsSegment = "secrets";

/** A page of an org: `orgPath("acme", "settings", "members")` → `/acme/settings/members`. */
export function orgPath(slug: string, ...segments: string[]): string {
  return ["", encodeURIComponent(slug), ...segments].join("/");
}
