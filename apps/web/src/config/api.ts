/**
 * Where the dashboard reaches the Go API, and the names the two agree on
 * (.docs/03-architecture/api.md#auth). The one home of these values (R2).
 */

/** Same-origin prefix the browser uses; `next.config.ts` rewrites it to the API. */
export const browserApiBase = "/api";

/** Default API address for local development (`go run ./cmd/api` in `backend`). */
const defaultApiUrl = "http://localhost:8080";

/**
 * The API's address as seen from the Next.js server: server components call it
 * directly and the `/api` rewrite proxies to it. Set `AUGUST_API_URL` at build
 * time too, because rewrites are fixed when the app is built.
 */
export function serverApiUrl(env: Record<string, string | undefined> = process.env): string {
  const raw = env.AUGUST_API_URL ?? defaultApiUrl;
  const url = new URL(raw);
  if (url.protocol !== "http:" && url.protocol !== "https:") {
    throw new Error(`AUGUST_API_URL must be an http(s) URL, got ${raw}`);
  }
  return url.toString().replace(/\/$/, "");
}

/** Header that carries the CSRF token (from `GET /v1/me`) on every mutating request. */
export const csrfHeader = "X-CSRF-Token";

/** The API's HttpOnly session cookie; server components forward it. */
export const sessionCookie = "__Host-august_session";
