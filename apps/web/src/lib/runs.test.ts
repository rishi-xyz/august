import { describe, expect, it } from "vitest";

import { aPhase, aRun, at, runStart } from "../../test/fixtures/runs";

import { formatCost, formatDuration } from "./format";
import { axisTicks, canStop, countsText, runDuration, runRef, waterfall } from "./runs";

const after = (seconds: number) => runStart + seconds * 1000;

describe("waterfall", () => {
  it("places phases on an axis from the run's start, and grows running ones to now", () => {
    const got = waterfall(aRun(), [aPhase("boot", 0, 30), aPhase("tests", 30)], after(50));
    expect(got.length).toBe(50_000);
    expect(got.rows.map((r) => [r.status, r.bar])).toEqual([
      ["passed", { start: 0, end: 30_000 }],
      ["running", { start: 30_000, end: 50_000 }],
    ]);
  });

  it("ends with the run, marking a phase it cut short as stopped", () => {
    const run = aRun({ status: "canceled", finished_at: at(40) });
    const got = waterfall(run, [aPhase("boot", 0)], after(9999));
    expect(got.length).toBe(40_000);
    expect(got.rows[0]).toMatchObject({ status: "stopped", bar: { start: 0, end: 40_000 } });
  });

  it("draws no bar for a phase that was skipped or is waiting", () => {
    const phases = [
      aPhase("flows", 5, 5, { status: "skipped" }),
      aPhase("quality", 5, undefined, { status: "pending" }),
    ];
    expect(waterfall(aRun(), phases, after(9)).rows.map((r) => r.bar)).toEqual([
      undefined,
      undefined,
    ]);
  });

  it("notes a phase's counts, or the step an unfinished boot is at", () => {
    const phases = [
      aPhase("boot", 0, 30, { summary: { step: "health" } }),
      aPhase("tests", 30, 40, { summary: { passed: 3 } }),
      aPhase("boot", 40, undefined, { summary: { step: "services" } }),
      aPhase("boot", 40, undefined, { summary: { step: "new in a later runner" } }),
    ];
    expect(waterfall(aRun(), phases, after(50)).rows.map((r) => r.note)).toEqual([
      "",
      "3 passed",
      "Start the services",
      "",
    ]);
  });

  it("copes with clocks that disagree and a run without times", () => {
    expect(waterfall(aRun(), [aPhase("boot", 0, 30)], after(-5)).length).toBe(30_000);
    const queued = aRun({ status: "queued" });
    delete queued.started_at;
    expect(waterfall(queued, [], after(0))).toEqual({ rows: [], length: 1 });
    expect(runDuration(queued, after(0))).toBeUndefined();
  });
});

describe("axisTicks", () => {
  it.each([
    [1, 1],
    [3500, 4],
    [50_000, 4],
    [185_000, 4],
    [7 * 3_600_000, 4],
  ])("draws round times within %i ms", (length, count) => {
    const ticks = axisTicks(length);
    expect(ticks).toHaveLength(count);
    expect(Math.max(...ticks)).toBeLessThanOrEqual(length);
  });
});

describe("labels", () => {
  it("names what a run tested", () => {
    expect(runRef(aRun())).toBe("PR #12");
    const push = aRun({ trigger: "push" });
    delete push.pr_number;
    expect(runRef(push)).toBe("feature/cart");
  });

  it("shows counts without zeros or anything that isn't a number", () => {
    expect(countsText({ passed: 11, failed: 0, timed_out: 1, suites: 1, note: "x" })).toBe(
      "11 passed · 1 timed out · 1 suite",
    );
  });

  it("lets a run be stopped only before triage", () => {
    expect(
      (["queued", "testing", "triaging", "passed"] as const).map((status) =>
        canStop(aRun({ status })),
      ),
    ).toEqual([true, true, false, false]);
  });

  it.each([
    [850, "850 ms"],
    [12_900, "12 s"],
    [180_000, "3 min"],
    [185_000, "3 min 5 s"],
    [3_840_000, "1 h 4 min"],
  ])("formats %i ms", (ms, want) => {
    expect(formatDuration(ms)).toBe(want);
  });

  it("formats costs", () => {
    expect(["0.412300", "0.001000", "0.000000"].map(formatCost)).toEqual([
      "$0.41",
      "<$0.01",
      "$0.00",
    ]);
  });
});
