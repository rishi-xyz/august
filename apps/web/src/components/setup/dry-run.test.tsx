import type { Finding, Run, RunPhase } from "@august/shared";
import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it, vi } from "vitest";

import { aFinding } from "../../../test/fixtures/findings";
import { aPhase, aRun, at } from "../../../test/fixtures/runs";
import { withSession } from "../../../test/fixtures/session";

import { DryRun } from "./dry-run";

vi.mock("next/navigation", () => ({ useRouter: () => ({ refresh: vi.fn() }) }));

const render = (over?: Partial<Run>, phases: RunPhase[] = [], findings: Finding[] = []) =>
  renderToStaticMarkup(
    withSession(
      "admin",
      <DryRun
        repoId="r1"
        setupId="s1"
        last={
          over
            ? {
                detail: {
                  run: aRun({ dry_run: true, trigger: "manual", ...over }),
                  repo_url: "https://github.com/acme/web",
                  phases,
                  flow_runs: [],
                },
                findings,
              }
            : null
        }
      />,
    ),
  );

const over = (status: Run["status"]): Partial<Run> => ({ status, finished_at: at(60) });

describe("DryRun", () => {
  it("offers a dry run, and says what it does first", () => {
    const html = render();
    expect(html).toContain("Start a dry run");
    expect(html).toContain("It runs the commands above");
    expect(html).not.toContain("Open the run");
  });

  it("follows the boot step by step, and can be stopped but not started twice", () => {
    const html = render({ status: "booting" }, [
      aPhase("boot", 0, undefined, { summary: { step: "setup" } }),
    ]);
    expect(html).toMatch(/aria-current="step"[^>]*>.*?Run the setup commands/s);
    expect(html).toContain("Stop run");
    expect(html).not.toContain("Try again");
    expect(render({ status: "queued" })).toContain("Getting a sandbox ready");
  });

  it("says how it ended, with the blocker's detail, and offers another", () => {
    expect(render(over("passed"))).toContain("The app boots with this file");
    expect(render(over("canceled"))).toContain("was stopped");
    expect(render(over("timed_out"))).toContain("took too long");
    expect(render(over("failed"))).toContain("The dry run failed");
    const blocked = render(
      over("blocked"),
      [],
      [aFinding({ title: "Setup failed", detail: "<b>exit 4</b>" })],
    );
    expect(blocked).toContain("Setup failed");
    expect(blocked).toContain("&lt;b&gt;exit 4&lt;/b&gt;");
    expect(blocked).toContain("Try again");
    expect(blocked).toContain("Open the run");
  });
});
