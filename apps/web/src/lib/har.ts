/** One request of a network log. */
export interface HarRequest {
  method: string;
  url: string;
  /** The response's HTTP status; 0 when there was none. */
  status: number;
  /** How long it took, in milliseconds. */
  time: number;
}

type Loose = Record<string, unknown>;

function prop(value: unknown, key: string): unknown {
  return typeof value === "object" && value !== null ? (value as Loose)[key] : undefined;
}

function num(value: unknown): number {
  return typeof value === "number" && Number.isFinite(value) ? Math.max(0, value) : 0;
}

/**
 * The requests in a HAR file, or null when it isn't one. The file comes from
 * the sandbox, so nothing about its shape is taken for granted.
 */
export function parseHar(text: string): HarRequest[] | null {
  let har: unknown;
  try {
    har = JSON.parse(text);
  } catch {
    return null;
  }
  const entries = prop(prop(har, "log"), "entries");
  if (!Array.isArray(entries)) {
    return null;
  }
  return entries.flatMap((entry: unknown) => {
    const request = prop(entry, "request");
    const method = prop(request, "method");
    const url = prop(request, "url");
    return typeof method === "string" && typeof url === "string"
      ? [
          {
            method,
            url,
            status: num(prop(prop(entry, "response"), "status")),
            time: num(prop(entry, "time")),
          },
        ]
      : [];
  });
}
