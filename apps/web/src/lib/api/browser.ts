/**
 * The API client for client components: same-origin through the `/api`
 * rewrite, so the session cookie and the browser's Origin reach the API.
 */
import { browserApiBase } from "@/config/api";
import { loginUrl } from "@/lib/return-to";

import { createApiClient, type ApiClient } from "./client";

/** Sends the browser to sign in, coming back to the current page. */
export function redirectToLogin(): void {
  window.location.assign(loginUrl(window.location.pathname + window.location.search));
}

/**
 * A browser client. Pass the CSRF token from `GET /v1/me` for mutations.
 * `redirectOn401` is off for the sign-in pages themselves, where a 401 means a
 * bad link rather than a missing session.
 */
export function browserApi(csrfToken?: string, redirectOn401 = true): ApiClient {
  return createApiClient({
    baseUrl: browserApiBase,
    csrfToken,
    ...(redirectOn401 ? { onUnauthorized: redirectToLogin } : {}),
  });
}
