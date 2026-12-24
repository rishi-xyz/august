/**
 * Scrubbing: removes secrets from a flow run's text artifacts before they
 * leave the sandbox. Test-user variable values become {{name}} everywhere
 * (a login request's body is in the HAR and the trace), and cookie and
 * authorization header values become "[redacted]" in any HAR-shaped JSON.
 * Screenshots and video cannot be scrubbed; they are masked instead.
 */
import { readFile, writeFile } from "node:fs/promises";

import { strFromU8, strToU8, unzipSync, type Zippable, zipSync } from "fflate";

import { hideVars, type StepContext } from "../explore/steps";

type Vars = StepContext["vars"];

const REDACTED = "[redacted]";
const SECRET_HEADERS = new Set(["cookie", "set-cookie", "authorization", "proxy-authorization"]);

/** v with cookie values and secret header values replaced, recursively. */
function redactJSON(v: unknown, key = ""): unknown {
  if (Array.isArray(v)) {
    return v.map((item: unknown) => {
      if (key === "cookies" && isRecord(item)) return { ...item, value: REDACTED };
      if (
        key === "headers" &&
        isRecord(item) &&
        SECRET_HEADERS.has(String(item.name).toLowerCase())
      ) {
        return { ...item, value: REDACTED };
      }
      return redactJSON(item);
    });
  }
  if (isRecord(v))
    return Object.fromEntries(Object.entries(v).map(([k, x]) => [k, redactJSON(x, k)]));
  return v;
}

function isRecord(v: unknown): v is Record<string, unknown> {
  return typeof v === "object" && v !== null && !Array.isArray(v);
}

/** t parsed as JSON when it looks like an object or array, else undefined. */
function parseJSON(t: string): unknown {
  const s = t.trim();
  if (!s.startsWith("{") && !s.startsWith("[")) return undefined;
  try {
    return JSON.parse(s) as unknown;
  } catch {
    return undefined;
  }
}

/**
 * The ways a value can appear in an artifact: as is, JSON-escaped,
 * URL-encoded (encodeURIComponent) and form-encoded (URLSearchParams, as
 * browsers send form posts).
 */
const ENCODINGS: readonly ((v: string) => string)[] = [
  (v) => v,
  (v) => JSON.stringify(v).slice(1, -1),
  encodeURIComponent,
  (v) => new URLSearchParams({ v }).toString().slice(2),
];

/**
 * text scrubbed: a JSON document, or each JSON line of a JSON-lines file
 * (a trace), has its secret headers and cookies redacted; then every
 * variable value, in each encoding, is hidden.
 */
export function scrubText(text: string, vars: Vars): string {
  const doc = parseJSON(text);
  let out =
    doc === undefined
      ? text
          .split("\n")
          .map((line) => {
            const v = parseJSON(line);
            return v === undefined ? line : JSON.stringify(redactJSON(v));
          })
          .join("\n")
      : JSON.stringify(redactJSON(doc));
  for (const encode of ENCODINGS) {
    out = hideVars(out, Object.fromEntries(Object.entries(vars).map(([k, v]) => [k, encode(v)])));
  }
  return out;
}

/** Scrubs a text file in place. */
export async function scrubFile(path: string, vars: Vars): Promise<void> {
  await writeFile(path, scrubText(await readFile(path, "utf8"), vars));
}

const UTF8 = new TextDecoder("utf-8", { fatal: true });

/** Scrubs every UTF-8 text entry of a zip file (a Playwright trace) in place. */
export async function scrubZip(path: string, vars: Vars): Promise<void> {
  const entries: Zippable = {};
  for (const [name, data] of Object.entries(unzipSync(new Uint8Array(await readFile(path))))) {
    try {
      UTF8.decode(data);
    } catch {
      // Binary: images, compressed already. Doing it again took minutes for a long trace.
      entries[name] = [data, { level: 0 }];
      continue;
    }
    entries[name] = strToU8(scrubText(strFromU8(data), vars));
  }
  await writeFile(path, zipSync(entries));
}
