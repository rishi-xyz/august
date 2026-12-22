/** Reaching a run's artifacts: links for the browser, and text read on the server. */
import type { paths } from "@august/shared";

import { browserApiBase, serverApiUrl, sessionCookie } from "@/config/api";

import { ApiError, expandPath } from "./client";

const route = "/v1/orgs/{org}/artifacts/{artifact_id}/download" satisfies keyof paths;

/** How long a server render waits for storage. */
const timeoutMs = 10_000;

/** Where the browser loads an artifact; the API redirects it to a short-lived storage URL. */
export function artifactHref(org: string, id: string): string {
  return browserApiBase + expandPath(route, { org, artifact_id: id });
}

/** The start of a text artifact. */
export interface ArtifactText {
  text: string;
  /** The file is longer than what was read. */
  truncated: boolean;
}

/**
 * Reads at most `maxBytes` of a text artifact, for a server component. The
 * API checks the visitor's session and answers with a storage URL; only the
 * API gets the session cookie, never storage.
 */
export async function readArtifact(
  org: string,
  id: string,
  maxBytes: number,
  session: string,
  doFetch: typeof fetch = fetch,
): Promise<ArtifactText> {
  const init = { redirect: "manual", cache: "no-store" } as const;
  const signal = AbortSignal.timeout(timeoutMs);
  const link = await doFetch(serverApiUrl() + expandPath(route, { org, artifact_id: id }), {
    ...init,
    signal,
    headers: { Cookie: `${sessionCookie}=${session}` },
  });
  const location = link.headers.get("Location");
  if (link.status !== 302 || !location) {
    throw new ApiError(link.status);
  }
  const file = await doFetch(location, { ...init, signal });
  if (!file.ok || !file.body) {
    throw new ApiError(file.status);
  }
  const decoder = new TextDecoder();
  const reader = file.body.getReader();
  let text = "";
  let left = maxBytes;
  for (;;) {
    const { done, value } = await reader.read();
    if (done) {
      return { text: text + decoder.decode(), truncated: false };
    }
    text += decoder.decode(value.subarray(0, left), { stream: true });
    if (value.length > left) {
      await reader.cancel();
      return { text, truncated: true };
    }
    left -= value.length;
  }
}
