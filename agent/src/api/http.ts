/**
 * Sends a recorded request. Node's own fetch, since it keeps no cookies: a
 * request sent signed out must be signed out.
 */
import type { Call } from "./traffic";

/** Longest wait for an answer. */
const ANSWER_MS = 10_000;
/** Of an answer's body, how much is kept. */
const MAX_BODY = 100_000;

/** An answer from the app. */
export interface Answer {
  /** The HTTP status; 0 when there was no answer. */
  status: number;
  body: string;
  /** The cookies it sets, as "name=value". */
  cookies: string[];
}

/** Sends c and returns the answer; redirects are not followed. */
export async function send(c: Call): Promise<Answer> {
  // Once more when the connection broke: the app may have closed one kept open.
  return (await once(c)) ?? (await once(c)) ?? NONE;
}

const NONE: Answer = { status: 0, body: "", cookies: [] };

async function once(c: Call): Promise<Answer | undefined> {
  try {
    const r = await fetch(c.url, {
      method: c.method,
      headers: c.headers,
      ...(c.body !== "" && { body: c.body }),
      redirect: "manual",
      signal: AbortSignal.timeout(ANSWER_MS),
    });
    return {
      status: r.status,
      body: (await r.text()).slice(0, MAX_BODY),
      cookies: r.headers.getSetCookie().map((v) => v.split(";")[0] ?? ""),
    };
  } catch (err) {
    return err instanceof DOMException && err.name === "TimeoutError" ? NONE : undefined;
  }
}
