/**
 * The API client for server components: calls the API directly and forwards
 * the visitor's session cookie. Reads only; mutations go through the browser
 * client so the API sees the browser's own Origin and CSRF token.
 */
import type { Features, Finding, Me, Org, RunDetail } from "@august/shared";
import { cookies } from "next/headers";
import { notFound, redirect } from "next/navigation";
import { cache } from "react";

import { serverApiUrl, sessionCookie } from "@/config/api";
import { orgPath } from "@/config/routes";
import { loginUrl } from "@/lib/return-to";

import { ApiError, createApiClient, type ApiClient } from "./client";

/**
 * A client for this request. A 401 sends the visitor to sign in, coming back
 * to `returnTo` afterwards when given.
 */
export async function serverApi(returnTo?: string): Promise<ApiClient> {
  const session = (await cookies()).get(sessionCookie)?.value;
  return createApiClient({
    baseUrl: serverApiUrl(),
    headers: session ? { Cookie: `${sessionCookie}=${session}` } : {},
    onUnauthorized: () => redirect(loginUrl(returnTo)),
  });
}

/** Runs `load`, turning the API's 404 into this route's not-found page. Other errors reach error.tsx. */
export async function orNotFound<T>(load: Promise<T>): Promise<T> {
  try {
    return await load;
  } catch (error) {
    if (error instanceof ApiError && error.status === 404) {
      notFound();
    }
    throw error;
  }
}

/**
 * The signed-in user, their orgs and the CSRF token, fetched once per request
 * (per `returnTo`). Without a session it sends the visitor to sign in, coming
 * back to `returnTo`.
 */
export const getMe = cache(async (returnTo?: string): Promise<Me> =>
  (await serverApi(returnTo)).get("/v1/me"),
);

/**
 * The server's optional features. An unreachable API counts as "nothing
 * optional", so the sign-in page still offers email; the error itself shows
 * up as soon as the visitor submits the form.
 */
export async function getFeatures(): Promise<Features> {
  return createApiClient({ baseUrl: serverApiUrl() })
    .get("/v1/features")
    .catch((): Features => ({ github_sign_in: false, github_app: false }));
}

/**
 * The org at `/[org]` from the signed-in user's memberships (`GET /v1/me`
 * carries role and capabilities), or this route's not-found page: the API
 * answers 404 to non-members too, so an org's existence never leaks. Without
 * a session, signing in returns to the org.
 */
export async function getOrg(slug: string): Promise<{ me: Me; org: Org }> {
  const me = await getMe(orgPath(slug));
  const org = me.orgs.find((o) => o.slug === slug);
  if (!org) {
    notFound();
  }
  return { me, org };
}

/** A run and what it found; the API's 404 when the org has no such run. */
export async function readRun(
  api: ApiClient,
  org: string,
  runId: string,
): Promise<{ detail: RunDetail; findings: Finding[] }> {
  const path = { org, run_id: runId };
  const [detail, findings] = await Promise.all([
    api.get("/v1/orgs/{org}/runs/{run_id}", { path }),
    api.get("/v1/orgs/{org}/runs/{run_id}/findings", { path }),
  ]);
  return { detail, findings };
}
