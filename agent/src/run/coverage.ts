/**
 * Browser code coverage for impact mode (checklist 4.5,
 * .docs/03-architecture/test-agent.md, "Impact mode"): which of the app's
 * source files a flow run executed. Chromium's block coverage says which
 * byte ranges of each script ran; the script's source map says which
 * source file each range came from. A source counts when code mapped to it
 * ran, so a bundle's modules that were never required do not.
 *
 * The result names sources as the source map does (webpack://…, absolute
 * build paths, URLs); the runner, which has the checkout, resolves them to
 * repository files (runner/impact Resolve). A script with no source map
 * counts by its URL path, which matches the source when a dev server
 * serves sources as they are (Vite). Only the app's own origin is read.
 */
import { decode, type SourceMapMappings } from "@jridgewell/sourcemap-codec";
import type { Page } from "playwright";

/** One script's coverage, as Playwright reports it. */
export type ScriptCoverage = Awaited<ReturnType<Page["coverage"]["stopJSCoverage"]>>[number];
type Range = ScriptCoverage["functions"][number]["ranges"][number];

/** A source map, flat or indexed (sections, as turbopack writes). */
export interface SourceMap {
  sources?: (string | null)[];
  sourceRoot?: string;
  mappings?: string;
  sections?: { offset: { line: number; column: number }; map: SourceMap }[];
}

/** Fetches a source map by absolute URL; undefined when it can't. */
export type FetchMap = (url: string) => Promise<SourceMap | undefined>;

/** The biggest source map read, in bytes. */
const MAX_MAP = 50 * 1024 * 1024;

/** Starts recording the scripts page runs; false when the browser can't (only Chromium can). */
export async function startCoverage(page: Page): Promise<boolean> {
  if (page.context().browser()?.browserType().name() !== "chromium") return false;
  await page.coverage.startJSCoverage({ resetOnNavigation: false });
  return true;
}

/**
 * Stops recording and returns the sources of the code that ran in scripts
 * from origin, sorted. Source maps are fetched through the page's own
 * request context, from origin only.
 */
export async function stopCoverage(page: Page, origin: string): Promise<string[]> {
  const scripts = await page.coverage.stopJSCoverage();
  return coveredSources(scripts, origin, async (url) => {
    if (new URL(url).origin !== origin) return undefined;
    const res = await page.request.get(url, { timeout: 10_000, failOnStatusCode: false });
    const body = res.ok() ? await res.body() : undefined;
    return body === undefined || body.length > MAX_MAP ? undefined : parseMap(body.toString());
  });
}

/** The sources of the code that ran in scripts from origin, sorted. */
export async function coveredSources(
  scripts: readonly ScriptCoverage[],
  origin: string,
  fetchMap: FetchMap,
): Promise<string[]> {
  const out = new Set<string>();
  for (const s of scripts) {
    const url = parseURL(s.url);
    if (url?.origin !== origin || s.source === undefined) continue;
    const ranges = s.functions.flatMap((f) => f.ranges);
    if (!ranges.some((r) => r.count > 0)) continue;
    const map = await loadMap(s.source, url, fetchMap).catch(() => undefined);
    if (map === undefined) {
      out.add(url.pathname);
      continue;
    }
    walk(map, lineStarts(s.source), { line: 0, column: 0 }, counter(ranges), out);
  }
  return [...out].sort();
}

/** The script's source map, from its last sourceMappingURL comment. */
async function loadMap(
  source: string,
  url: URL,
  fetchMap: FetchMap,
): Promise<SourceMap | undefined> {
  const ref = [...source.matchAll(/\/\/[#@][ \t]*sourceMappingURL=([^\s'"]+)/g)].at(-1)?.[1];
  if (ref === undefined) return undefined;
  const data = /^data:application\/json[^,]*?(;base64)?,(.*)$/s.exec(ref);
  if (data !== null) {
    const text = data[1]
      ? Buffer.from(data[2] ?? "", "base64").toString()
      : decodeURIComponent(data[2] ?? "");
    return parseMap(text);
  }
  return fetchMap(new URL(ref, url).href);
}

/** Parses a source map; undefined when it is not one. */
function parseMap(text: string): SourceMap | undefined {
  const m: unknown = JSON.parse(text);
  return typeof m === "object" && m !== null ? m : undefined;
}

/** Parses url, undefined when it is not an absolute URL. */
function parseURL(url: string): URL | undefined {
  try {
    return new URL(url);
  } catch {
    return undefined;
  }
}

/** The offset each line of source starts at. */
function lineStarts(source: string): number[] {
  const starts = [0];
  for (let i = source.indexOf("\n"); i >= 0; i = source.indexOf("\n", i + 1)) starts.push(i + 1);
  return starts;
}

/**
 * Adds to out the sources of map's segments that ran. at is where map
 * starts in the script (an indexed map's section offset).
 */
function walk(
  map: SourceMap,
  starts: readonly number[],
  at: { line: number; column: number },
  countAt: (offset: number) => number,
  out: Set<string>,
): void {
  for (const s of map.sections ?? []) {
    walk(
      s.map,
      starts,
      {
        line: at.line + s.offset.line,
        column: s.offset.line === 0 ? at.column + s.offset.column : s.offset.column,
      },
      countAt,
      out,
    );
  }
  if (map.mappings === undefined) return;
  const root = map.sourceRoot ? map.sourceRoot.replace(/\/?$/, "/") : "";
  const lines: SourceMapMappings = decode(map.mappings);
  lines.forEach((segments, l) => {
    const start = starts[at.line + l];
    if (start === undefined) return;
    for (const seg of segments) {
      const index = seg[1];
      const source = index === undefined ? undefined : map.sources?.[index];
      if (typeof source !== "string") continue;
      const column = seg[0] + (l === 0 ? at.column : 0);
      if (countAt(start + column) > 0) out.add(root + source);
    }
  });
}

/**
 * How often the code at an offset ran: the count of the innermost range
 * holding it. V8's ranges nest, so a sweep over increasing offsets keeps
 * the ranges holding the current one on a stack; a smaller offset than the
 * last restarts the sweep.
 */
export function counter(ranges: readonly Range[]): (offset: number) => number {
  // Outer ranges first: by start, then the longer one (sort is stable).
  const sorted = [...ranges].sort(
    (a, b) => a.startOffset - b.startOffset || b.endOffset - a.endOffset,
  );
  let next = 0;
  let last = -1;
  let stack: Range[] = [];
  return (offset) => {
    if (offset < last) [next, stack] = [0, []];
    last = offset;
    for (let r = sorted[next]; r !== undefined && r.startOffset <= offset; r = sorted[++next]) {
      while ((stack.at(-1)?.endOffset ?? Infinity) <= r.startOffset) stack.pop();
      stack.push(r);
    }
    while ((stack.at(-1)?.endOffset ?? Infinity) <= offset) stack.pop();
    return stack.at(-1)?.count ?? 0;
  };
}
