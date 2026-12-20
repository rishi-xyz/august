import { describe, expect, it } from "vitest";

import type { Step } from "../explore/steps";
import type { Target } from "../explore/target";
import { flowRunReport, healedVersion, type ReplayFlow } from "./report";
import type { FlowRunResult, StepResult } from "./run";

const old: Target = { kind: "testId", value: "create-btn-old" };
const button: Target = { kind: "role", value: "button", name: "Create" };
const steps: Step[] = [
  { action: "goto", url: "/projects" },
  { action: "click", target: old },
];
const flow: ReplayFlow = {
  flow_id: "f",
  slug: "create-project",
  name: "Create project",
  smoke: false,
  version_id: "v1",
  version: 1,
  steps,
  coverage_files: [],
};
const gotoResult: StepResult = {
  index: 1,
  action: "goto",
  code: 'await page.goto("/projects");',
  status: "passed",
  durationMs: 300,
  screenshot: "/out/step-001.png",
};
const healed: FlowRunResult = {
  status: "passed",
  durationMs: 900,
  steps: [
    gotoResult,
    {
      index: 2,
      action: "click",
      code: 'await page.getByRole("button", { name: "Create", exact: true }).click();',
      status: "passed",
      durationMs: 600,
      screenshot: "/out/step-002.png",
      healedFrom: old,
    },
  ],
  artifacts: [],
  healed: [
    { action: "goto", url: "/projects" },
    { action: "click", target: button },
  ],
};

describe("flowRunReport", () => {
  it("reports a healed run as a heal run, with uploaded screenshots only", () => {
    const r = flowRunReport("v1", healed, new Map([["/out/step-002.png", "a2"]]));

    expect(r).toEqual({
      flow_version_id: "v1",
      mode: "heal",
      status: "passed",
      duration_ms: 900,
      steps: [
        {
          action: "goto",
          code: 'await page.goto("/projects");',
          status: "passed",
          duration_ms: 300,
        },
        {
          action: "click",
          code: healed.steps[1]?.code,
          status: "passed",
          duration_ms: 600,
          screenshot: "a2",
          healed_from: old,
        },
      ],
    });
  });

  it("reports a plain replay, capping a long error at the contract's limit", () => {
    const failed: FlowRunResult = {
      status: "failed",
      durationMs: 10,
      steps: [{ ...gotoResult, status: "failed", error: "x".repeat(6000) }],
      artifacts: [],
    };
    const r = flowRunReport("v1", failed, new Map());

    expect(r.mode).toBe("replay");
    expect(r.steps[0]?.error).toHaveLength(5000);
    expect(r).not.toHaveProperty("coverage_files");
  });

  it("carries the coverage files it is given", () => {
    const r = flowRunReport("v1", healed, new Map(), ["app/page.tsx"]);

    expect(r.coverage_files).toEqual(["app/page.tsx"]);
  });
});

describe("healedVersion", () => {
  it("proposes the healed steps with their script", () => {
    const v = healedVersion(flow, healed);

    expect(v?.steps).toEqual(healed.healed);
    expect(v?.script).toContain('test("Create project"');
    expect(v?.script).toContain('getByRole("button", { name: "Create", exact: true })');
  });

  it("proposes nothing when nothing was healed or the flow still failed", () => {
    const plain: FlowRunResult = { ...healed, steps: [gotoResult] };
    delete plain.healed;
    expect(healedVersion(flow, plain)).toBeUndefined();
    expect(healedVersion(flow, { ...healed, status: "failed" })).toBeUndefined();
  });
});
