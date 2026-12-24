import type { RunFlow, StepResult } from "@august/shared";
import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";

import { aFinding } from "../../../test/fixtures/findings";
import { aPhase, aRun, aRunFlow, at, runStart } from "../../../test/fixtures/runs";

import { FlowEvidence } from "./flow-evidence";
import { PhaseWaterfall } from "./phase-waterfall";
import { RunFacts } from "./run-facts";
import { RunFindings } from "./run-findings";
import { RunFlows } from "./run-flows";
import { RunControls, RunRoutes } from "./run-tried";
import { RunsTable } from "./runs-table";

const now = runStart + 60_000;

describe("RunsTable", () => {
  it("links each run and shows new findings out of all", () => {
    const run = aRun({ findings: 3, new_findings: 1, status: "failed", finished_at: at(125) });
    const html = renderToStaticMarkup(<RunsTable org="acme" runs={[run]} now={now} />);
    expect(html).toContain(`href="/acme/runs/${run.id}"`);
    for (const text of ["acme/web · PR #12", "Failed", "of 3", "2 min 5 s", "$0.41", "0123456"]) {
      expect(html).toContain(text);
    }
  });

  it("marks a dry run", () => {
    const run = aRun({ trigger: "manual", dry_run: true });
    const html = renderToStaticMarkup(<RunsTable org="acme" runs={[run]} now={now} />);
    expect(html).toContain("Dry run");
    expect(html).not.toContain("Manual");
  });
});

describe("PhaseWaterfall", () => {
  it("gives every phase its status, time and counts as text, and a bar on the axis", () => {
    const phases = [
      aPhase("boot", 0, 15),
      aPhase("tests", 15, 45, { status: "failed", summary: { passed: 11, failed: 1 } }),
      aPhase("flows", 45),
    ];
    const html = renderToStaticMarkup(<PhaseWaterfall run={aRun()} phases={phases} now={now} />);
    for (const text of [
      "Boot",
      "Passed",
      "Your tests",
      "Failed",
      "11 passed · 1 failed",
      "Running",
    ]) {
      expect(html).toContain(text);
    }
    expect(html).toContain("left:25%;width:50%");
  });
});

describe("FlowEvidence", () => {
  const step = (n: number, over: Partial<StepResult> = {}): StepResult => ({
    action: "click",
    code: `await page.getByText("b${String(n)}", { exact: true }).click();`,
    status: "passed",
    duration_ms: 10,
    screenshot: `s${String(n)}`,
    ...over,
  });
  const render = (flow: RunFlow, steps: StepResult[]) =>
    renderToStaticMarkup(
      <FlowEvidence org="acme" runHref="/acme/runs/r1" flow={flow} steps={steps} />,
    );

  it("says why a flow failed and shows its last steps, each linked to its place", () => {
    const steps = [1, 2, 3, 4, 5, 6].map((n) => step(n));
    const error = 'page.getByText("b7", { exact: true }) matches 0 elements; name exactly one';
    const html = render(aRunFlow({ status: "failed" }), [
      ...steps,
      step(7, { status: "failed", error }),
    ]);
    for (const text of [
      "Step 7 of 7: Click “b7”",
      "“b7” isn&#x27;t on the page.",
      "matches 0 elements",
      "Failed here",
      "The last 5 of 7 steps",
      'href="/acme/runs/r1/flows/x1?step=3"',
    ]) {
      expect(html).toContain(text);
    }
    expect(html).not.toContain("artifacts/s2/");
  });

  it("asks for a review of a flow that was just found", () => {
    const html = render(aRunFlow({ mode: "explore" }), [step(1)]);
    expect(html).toContain("Review the flow");
    expect(html).toContain("never checks a result");
    expect(html).toContain('href="/acme/flows/f1?version=2"');
  });
});

describe("RunFacts", () => {
  it("links the pull request and commit on GitHub and notes a fork", () => {
    const html = renderToStaticMarkup(
      <RunFacts
        detail={{ run: aRun({ from_fork: true }), repo_url: "https://github.com/acme/web" }}
        now={now}
      />,
    );
    expect(html).toContain('href="https://github.com/acme/web/pull/12"');
    expect(html).toContain("/commit/0123456789abcdef");
    expect(html).toContain("from a fork");
  });
});

describe("RunFindings", () => {
  it("shows findings as plain text, and a fix only as a suggestion", () => {
    const finding = aFinding({
      title: "<script>alert(1)</script>",
      location: { file: "src/cart.ts", line: 42 },
      repro_steps: ["Open /cart"],
      suggested_fix: "Check for an empty cart.",
    });
    const html = renderToStaticMarkup(<RunFindings org="acme" findings={[finding]} />);
    expect(html).not.toContain("<script>");
    for (const text of [
      "High",
      "New",
      "src/cart.ts:42",
      "Open /cart",
      "August never applies it",
      'href="/acme/findings/f1"',
    ]) {
      expect(html).toContain(text);
    }
  });
});

describe("RunControls", () => {
  it("counts what was tried and shows what needs a look before what worked", () => {
    const base = { kind: "textbox", page: "/cart" };
    const html = renderToStaticMarkup(
      <RunControls
        controls={[
          { ...base, name: "Coupon", outcome: "failed", note: "something covers it" },
          { ...base, name: "Partner", outcome: "skipped" },
          { ...base, name: "Pay", outcome: "worked" },
        ]}
      />,
    );
    expect(html).toContain("tried 2 of the 3 it found, without AI. 1 worked.");
    expect(html).toContain("something covers it");
    expect(html).toContain("text field");
    expect(html.indexOf("Partner")).toBeLessThan(html.indexOf("<details"));
    expect(html.indexOf(">Pay<")).toBeGreaterThan(html.indexOf("<details"));
    expect(renderToStaticMarkup(<RunControls controls={[]} />)).toBe("");

    const backend = renderToStaticMarkup(
      <RunRoutes routes={[{ name: "POST /api/orders", kind: "request", outcome: "failed" }]} />,
    );
    expect(backend).toContain("Problem found");
    expect(backend).toContain("sent 1 of your");
    expect(backend).not.toContain("<details");
  });
});

describe("RunFlows", () => {
  it("shows how each flow went and what was healed", () => {
    const html = renderToStaticMarkup(
      <RunFlows runHref="/acme/runs/r1" flows={[aRunFlow({ mode: "heal", healed_steps: 1 })]} />,
    );
    for (const text of [
      "Sign up",
      "v2",
      "Replayed with healing",
      "(1 healed)",
      "1 s",
      'href="/acme/runs/r1/flows/x1"',
    ]) {
      expect(html).toContain(text);
    }
  });
});
