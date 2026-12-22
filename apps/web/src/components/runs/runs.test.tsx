import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";

import { aFinding } from "../../../test/fixtures/findings";
import { aPhase, aRun, at, runStart } from "../../../test/fixtures/runs";

import { PhaseWaterfall } from "./phase-waterfall";
import { RunFacts } from "./run-facts";
import { RunFindings } from "./run-findings";
import { RunFlows } from "./run-flows";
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

describe("RunFlows", () => {
  it("shows how each flow went and what was healed", () => {
    const html = renderToStaticMarkup(
      <RunFlows
        runHref="/acme/runs/r1"
        flows={[
          {
            id: "x1",
            flow_id: "f1",
            flow_name: "Sign up",
            flow_version: 2,
            mode: "heal",
            status: "passed",
            duration_ms: 1200,
            steps: 5,
            healed_steps: 1,
            created_at: at(50),
          },
        ]}
      />,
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
