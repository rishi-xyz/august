import { describe, expect, it } from "vitest";

import { aFinding } from "../../test/fixtures/findings";
import { aPhase, aRun, aRunFlow, at, runStart } from "../../test/fixtures/runs";

import { formatCost, formatDuration } from "./format";
import {
  axisTicks,
  canStop,
  countsText,
  flowsToShow,
  runDuration,
  runRef,
  runVerdict,
  waterfall,
} from "./runs";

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

describe("runVerdict", () => {
  const failed = aRun({ status: "failed" });
  const lost = aRunFlow({ status: "failed" });
  const verdict = (over: Partial<Parameters<typeof runVerdict>[0]>, findings = 0) =>
    runVerdict(
      { run: failed, phases: [], flow_runs: [], ...over },
      Array.from({ length: findings }, () => aFinding()),
    );

  it("names what failed: the flow, how many, the tests, or the findings", () => {
    expect(verdict({ flow_runs: [lost, aRunFlow()] })).toBe("Sign up failed");
    expect(verdict({ flow_runs: [lost, lost, aRunFlow()] })).toBe("2 of 3 flows failed");
    expect(verdict({ phases: [aPhase("tests", 0, 5, { status: "failed" })] })).toBe(
      "Your tests failed",
    );
    expect(verdict({}, 1)).toBe("Failed on 1 finding");
    expect(verdict({})).toBe("Failed");
  });

  it("says that a passing run still found something, and what a live one is doing", () => {
    expect(verdict({ run: aRun({ status: "passed" }) })).toBe("Everything passed");
    expect(verdict({ run: aRun({ status: "passed" }) }, 2)).toBe("Passed, with 2 findings");
    expect(
      verdict({ run: aRun({ status: "passed" }), flow_runs: [aRunFlow({ mode: "explore" })] }),
    ).toBe("Passed, with 1 new flow to review");
    expect(verdict({ run: aRun() })).toBe("Testing the app");
  });
});

describe("flowsToShow", () => {
  it("prefers failed flows, then new ones, and at most three", () => {
    const lost = aRunFlow({ status: "failed" });
    const found = aRunFlow({ mode: "explore" });
    expect(flowsToShow([aRunFlow(), found, lost])).toEqual([lost]);
    expect(flowsToShow([aRunFlow(), found])).toEqual([found]);
    expect(flowsToShow(Array(5).fill(lost) as [])).toHaveLength(3);
    expect(flowsToShow([aRunFlow()])).toEqual([]);
  });
});
