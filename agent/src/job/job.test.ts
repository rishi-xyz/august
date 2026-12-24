import { readFile, readdir, writeFile } from "node:fs/promises";
import { join } from "node:path";

import { describe, expect, it } from "vitest";

import type { Step } from "../explore/steps";
import { useTestEnv } from "../explore/testapp";
import { scripted, type Reply } from "../llm/scripted";
import { Job, runJob, type JobResult } from "./job";
import { main } from "./main";

const env = useTestEnv();
const create = (button: Step): Step[] => [
  { action: "goto", url: "/projects" },
  { action: "fill", target: { kind: "label", value: "Project name" }, value: "Beta" },
  button,
  {
    action: "assert_text",
    target: { kind: "role", value: "status" },
    text: "Project created: Beta",
  },
];
const working = create({ action: "click", target: { kind: "testId", value: "create-project" } });
const broken = create({ action: "click", target: { kind: "testId", value: "create-btn-old" } });
const wrong: Step[] = [
  { action: "goto", url: "/projects" },
  { action: "assert_visible", target: { kind: "text", value: "No such heading" } },
];

const flow = (name: string, steps: Step[]) => ({
  flow_id: `f-${name}`,
  version_id: `v-${name}`,
  name,
  slug: name,
  smoke: false,
  version: 1,
  steps,
  coverage_files: [],
});

/** A job for the test app writing into a fresh directory. */
function job(name: string, more: Partial<Job> = {}): Job {
  return Job.parse({
    base_url: env.app.url,
    out_dir: join(env.dir, name),
    step_timeout_ms: 500,
    ...more,
  });
}

describe("runJob", () => {
  it("replays flows, heals a broken target and reproduces a failure", async () => {
    const retarget: Reply = {
      tool: "retarget",
      input: { target: { kind: "role", value: "button", name: "Create" } },
    };
    const { llm } = scripted([retarget]);
    const j = job("replay", {
      replay: [flow("works", working), flow("heals", broken), flow("fails", wrong)],
    });
    const r = await runJob(j, { browser: env.browser, llm });

    const [works, heals, fails] = r.replays;
    expect(works?.report).toMatchObject({
      flow_version_id: "v-works",
      mode: "replay",
      status: "passed",
    });
    expect(works?.healed).toBeUndefined();
    expect(works?.coverage).toBeUndefined(); // not asked for
    expect(works?.reproduction).toBeUndefined();
    // Paths are relative to out_dir, for the runner to map to artifact IDs.
    expect(works?.report?.steps[0]?.screenshot).toBe("replay-001/step-001.png");
    expect(works?.artifacts.map((a) => a.path)).toContain("replay-001/trace.zip");

    expect(heals?.report).toMatchObject({ mode: "heal", status: "passed" });
    expect(heals?.healed?.steps[2]).toEqual({
      action: "click",
      target: { kind: "role", value: "button", name: "Create" },
    });

    expect(fails?.report?.status).toBe("failed");
    expect(fails?.healed).toBeUndefined();
    expect(fails?.reproduction).toEqual({ attempts: 1, failures: 1 });
    // The second run's artifacts are not kept.
    expect(await readdir(j.out_dir)).toEqual(["replay-001", "replay-002", "replay-003"]);
  });

  it("does not heal without a model, and explores only with one", async () => {
    const off = await runJob(
      job("no-llm", { replay: [flow("heals", broken)], explore: { max_flows: 1, known: [] } }),
      {
        browser: env.browser,
      },
    );
    expect(off.replays[0]?.report?.status).toBe("failed");
    expect(off.explore).toBeUndefined();

    const { llm } = scripted([
      { tool: "click", input: { target: { kind: "role", value: "link", name: "Projects" } } },
      {
        tool: "assert_visible",
        input: { target: { kind: "role", value: "heading", name: "Projects" } },
      },
      { tool: "finish_flow", input: { name: "Open projects", description: "The list opens." } },
      "DONE",
    ]);
    const on = await runJob(job("explore", { explore: { max_flows: 2, known: ["Sign in"] } }), {
      browser: env.browser,
      llm,
    });
    expect(on.explore?.stop).toBe("done");
    expect(on.explore?.drafts.map((d) => d.name)).toEqual(["Open projects"]);
    expect(on.explore?.drafts[0]?.script).toContain("test(");
    // Each draft comes with its recording, by paths the runner can find.
    expect(on.explore?.runs).toHaveLength(1);
    const recorded = on.explore?.runs[0];
    expect(recorded?.report).toMatchObject({ mode: "explore", status: "passed" });
    expect(recorded?.report.steps.map((s) => s.screenshot)).toEqual([
      "explore-001/step-000.png",
      "explore-001/step-001.png",
      "explore-001/step-002.png",
    ]);
    expect(recorded?.artifacts[0]).toMatchObject({
      kind: "video",
      path: "explore-001/video.webm",
    });
  });

  it("says when a flow it explored does not work a second time", async () => {
    const role = (value: string, name: string) => ({ kind: "role", value, name });
    const { llm } = scripted([
      { tool: "goto", input: { url: "/ticket" } },
      // The page makes up a new number for each visit.
      { tool: "assert_visible", input: { target: role("heading", "Ticket 1") } },
      { tool: "finish_flow", input: { name: "Get a ticket", description: "A ticket is shown." } },
      "DONE",
    ]);
    const r = await runJob(job("again", { explore: { max_flows: 2, known: [] } }), {
      browser: env.browser,
      llm,
    });
    expect(r.explore?.drafts[0]?.description).toMatch(
      /^A ticket is shown\. Careful: .* a second time, at step 2\./,
    );
  });

  it("tries every control without a model, and saves after each part", async () => {
    const saved: JobResult[] = [];
    const shop = { base_url: `${env.app.url}/shop`, crawl: true, ignore_paths: ["/lost"] };
    const r = await runJob(job("crawl", shop), {
      browser: env.browser,
      save: (soFar) => Promise.resolve(void saved.push({ ...soFar })),
    });
    expect(r.crawl?.error).toBeUndefined();
    const outcomes = Object.fromEntries((r.crawl?.controls ?? []).map((c) => [c.name, c.outcome]));
    expect(outcomes).toMatchObject({ Boom: "worked", Idle: "no_effect", Lost: "skipped" });
    const shots = (r.crawl?.issues ?? []).flatMap((i) => i.screenshot ?? []);
    expect(shots[0]).toBe("crawl-issue-001.png");
    expect(saved.map((s) => s.crawl === undefined)).toEqual([true, false]);
  });

  it("refuses a job with a step it does not know", () => {
    const bad = flow("bad", [{ action: "eval", code: "1" } as unknown as Step]);
    expect(
      Job.safeParse({ base_url: "http://app:3000", out_dir: "/o", replay: [bad] }).success,
    ).toBe(false);
  });
});

describe("main", () => {
  it("writes result.json and exits 0; a bad job exits 2", async () => {
    const path = join(env.dir, "job.json");
    const out = join(env.dir, "main");
    await writeFile(
      path,
      JSON.stringify({
        base_url: env.app.url,
        out_dir: out,
        coverage: true,
        replay: [flow("works", working)],
      }),
    );
    expect(await main(path)).toBe(0);
    const r = JSON.parse(await readFile(join(out, "result.json"), "utf8")) as JobResult;
    expect(r.replays[0]?.report?.status).toBe("passed");
    // Recorded when asked for (what it holds is coverage.test.ts's concern).
    expect(Array.isArray(r.replays[0]?.coverage)).toBe(true);

    await writeFile(path, JSON.stringify({ base_url: "not a url", out_dir: out }));
    expect(await main(path)).toBe(2);
    expect(await main(undefined)).toBe(2);
  });
});
