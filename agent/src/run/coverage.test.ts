import { join } from "node:path";

import { encode } from "@jridgewell/sourcemap-codec";
import { describe, expect, it, vi } from "vitest";

import { BUNDLE_SOURCES, useTestEnv } from "../explore/testapp";
import { counter, coveredSources, type ScriptCoverage } from "./coverage";
import { runFlow } from "./run";

const env = useTestEnv();

const ORIGIN = "http://app.test";

/** A script's coverage: source, and the [start, end, count] ranges of one function. */
function script(url: string, source: string, ranges: [number, number, number][]): ScriptCoverage {
  return {
    url,
    scriptId: url,
    source,
    functions: [
      {
        functionName: "",
        isBlockCoverage: true,
        ranges: ranges.map(([startOffset, endOffset, count]) => ({
          startOffset,
          endOffset,
          count,
        })),
      },
    ],
  };
}

describe("runFlow coverage", () => {
  it("records the sources of the code that ran, not of modules that never did", async () => {
    const steps = [{ action: "goto" as const, url: "/bundle" }];
    const run = (coverage: boolean, dir: string) =>
      runFlow({
        browser: env.browser,
        baseURL: env.app.url,
        steps,
        outDir: join(env.dir, dir),
        coverage,
      });

    const on = await run(true, "cov-on");
    const off = await run(false, "cov-off");

    expect(on.status).toBe("passed");
    expect(on.coverage).toEqual([
      `webpack://test-app/${BUNDLE_SOURCES[2] ?? ""}`,
      `webpack://test-app/${BUNDLE_SOURCES[0] ?? ""}`,
    ]);
    expect(off).not.toHaveProperty("coverage");
  });
});

describe("coveredSources", () => {
  it("reads inline and indexed maps, and keeps to the app's own scripts", async () => {
    // "aaaa\nbbbb": line 0 maps to a.ts, line 1 (offset 5) to b.ts through a section.
    const section = { version: 3, sources: ["b.ts"], mappings: encode([[[0, 0, 0, 0]]]) };
    const indexed = {
      version: 3,
      sections: [
        {
          offset: { line: 0, column: 0 },
          map: { version: 3, sources: ["a.ts"], mappings: encode([[[0, 0, 0, 0]]]) },
        },
        { offset: { line: 1, column: 0 }, map: section },
      ],
    };
    const inline = `//# sourceMappingURL=data:application/json;base64,${Buffer.from(JSON.stringify(indexed)).toString("base64")}`;
    const fetchMap = vi.fn(() =>
      Promise.resolve({ version: 3, sources: ["c.ts"], mappings: encode([[[0, 0, 0, 0]]]) }),
    );

    const got = await coveredSources(
      [
        script(`${ORIGIN}/indexed.js`, `aaaa\nbbbb\n${inline}`, [
          [0, 100, 1],
          [0, 4, 0],
        ]), // a.ts did not run
        script(`${ORIGIN}/vite/src/main.tsx?t=1`, "x()", [[0, 3, 1]]), // no map: its URL path
        script(`${ORIGIN}/fetched.js`, "c()\n//# sourceMappingURL=maps/fetched.js.map", [
          [0, 40, 1],
        ]),
        script(`${ORIGIN}/idle.js`, "d()", [[0, 3, 0]]), // nothing ran
        script("https://cdn.example/lib.js", "e()", [[0, 3, 1]]), // another origin
      ],
      ORIGIN,
      fetchMap,
    );

    expect(got).toEqual(["/vite/src/main.tsx", "b.ts", "c.ts"]);
    expect(fetchMap.mock.calls).toEqual([[`${ORIGIN}/maps/fetched.js.map`]]);
  });

  it("counts a script by its URL path when its map cannot be read", async () => {
    const got = await coveredSources(
      [
        script(`${ORIGIN}/broken.js`, "f()\n//# sourceMappingURL=data:application/json,{nope", [
          [0, 3, 1],
        ]),
      ],
      ORIGIN,
      () => Promise.resolve(undefined),
    );

    expect(got).toEqual(["/broken.js"]);
  });
});

describe("counter", () => {
  it("answers with the innermost range's count, in any order", () => {
    const r = (startOffset: number, endOffset: number, count: number) => ({
      startOffset,
      endOffset,
      count,
    });
    const countAt = counter([r(0, 100, 1), r(10, 20, 0), r(12, 14, 3), r(50, 60, 0)]);

    expect([0, 10, 12, 14, 20, 55, 60, 100].map(countAt)).toEqual([1, 0, 3, 0, 1, 0, 1, 0]);
    expect(countAt(13)).toBe(3); // a smaller offset restarts the sweep
  });
});
