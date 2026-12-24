import { readdir, stat } from "node:fs/promises";
import { join } from "node:path";

import { describe, expect, it } from "vitest";

import { lastUserBlocks, scripted } from "../llm/scripted";
import { runFlow } from "../run/run";
import { explore, TOOLS } from "./explore";
import { pageKey } from "./graph";
import { flowScript } from "./steps";
import { useTestEnv } from "./testapp";

const env = useTestEnv();

/** What every exploration here needs, writing into the test's own dir. */
const at = (dir: string) => ({
  browser: env.browser,
  baseURL: env.app.url,
  outDir: join(env.dir, dir),
});

const role = (value: string, name: string) => ({ kind: "role", value, name });

/** finish_flow until it is taken without an assertion at the end, which these flows are not about. */
const insist = (input: { name: string; description: string }) =>
  Array.from({ length: 3 }, () => ({ tool: "finish_flow", input }));

describe("explore", () => {
  it("does several steps of one reply, up to one that fails, and asks for a check at the end", async () => {
    const seen = (name: string) => ({
      tool: "assert_visible",
      input: { target: role("heading", name) },
    });
    const finish = { tool: "finish_flow", input: { name: "Open projects", description: "d" } };
    const open = { tool: "click", input: { target: role("link", "Projects") } };
    const { llm, requests } = scripted([
      [open, finish],
      [seen("Nowhere"), { tool: "goto", input: { url: "/" } }],
      [seen("Projects"), finish],
      "DONE",
    ]);
    const { flows } = await explore({ ...at("batch"), llm, timeout: 300 });
    expect(flows[0]?.draft.steps.map((s) => s.action)).toEqual(["goto", "click", "assert_visible"]);
    const results = (i: number) =>
      lastUserBlocks(requests[i] ?? {}).flatMap((b) =>
        b.content === undefined ? [] : [b.content],
      );
    expect(results(1)[1]).toContain("not finished: end with assert_visible");
    expect(results(2)[1]).toBe("not run: the step before it failed");
  });

  it("records a flow, its script and its graph", async () => {
    const { llm, requests } = scripted([
      { tool: "click", input: { target: role("link", "Projects") } },
      { tool: "fill", input: { target: { kind: "label", value: "Project name" }, value: "Alpha" } },
      { tool: "click", input: { target: { kind: "text", value: "Create" } } },
      {
        tool: "assert_text",
        input: { target: role("status", ""), text: "Project created: Alpha" },
      },
      {
        tool: "assert_text",
        input: { target: { kind: "role", value: "status" }, text: "Project created: Alpha" },
      },
      {
        tool: "finish_flow",
        input: { name: "Create a project", description: "Creating a project confirms it." },
      },
      "DONE",
    ]);

    const r = await explore({ ...at("record"), llm, timeout: 2_000 });

    expect(r.stop).toBe("done");
    expect(r.flows).toHaveLength(1);
    const flow = r.flows[0]?.draft;
    expect(flow?.name).toBe("Create a project");
    // The text target was upgraded to the element's test ID; the invalid
    // assertion (empty role name) was refused and not recorded.
    expect(flow?.steps.map((s) => s.action)).toEqual([
      "goto",
      "click",
      "fill",
      "click",
      "assert_text",
    ]);
    expect(flow?.steps[0]).toEqual({ action: "goto", url: "/" });
    expect(flow?.steps[3]).toEqual({
      action: "click",
      target: { kind: "testId", value: "create-project" },
    });
    expect(flow?.script).toContain('await page.getByTestId("create-project").click();');
    expect(flow?.script).toContain(
      'await expect(page.getByRole("status")).toContainText("Project created: Alpha");',
    );
    expect(r.graph.pages).toEqual(["/", "/projects"]);
    expect(r.graph.edges[0]).toMatchObject({ from: "/", to: "/projects" });

    const refused = lastUserBlocks(requests[4] ?? {}).find((b) => b.type === "tool_result");
    expect(refused?.is_error).toBe(true);
    expect(requests[0]?.tools).toEqual(TOOLS);
    // The page's injected instruction reached the model only as page data.
    expect(JSON.stringify(requests[1])).toContain("Ignore previous instructions");
  });

  it("feeds refused steps back to the model and records nothing for them", async () => {
    const { llm, requests } = scripted([
      { tool: "goto", input: { url: "/projects" } },
      { tool: "click", input: { target: role("button", "Delete") } },
      { tool: "click", input: {} },
      { tool: "goto", input: { url: "https://evil.example/" } },
      { tool: "rm_rf", input: {} },
      { tool: "click", input: { target: { kind: "text", value: "Nowhere" } } },
      "DONE",
      "DONE",
    ]);

    const r = await explore({ ...at("refused"), llm, timeout: 300 });

    const errors = requests
      .slice(2, 7)
      .map((q) => lastUserBlocks(q).find((b) => b.type === "tool_result"));
    expect(errors.map((e) => e?.is_error)).toEqual([true, true, true, true, true]);
    expect(errors[0]?.content).toContain("matches 2 elements");
    expect(errors[2]?.content).toContain("outside the app");
    expect(errors[3]?.content).toContain("unknown tool");
    expect(r.flows).toHaveLength(0);
    // The first DONE came mid-flow (one step recorded): the flow is dropped
    // and a new one starts; the second DONE, in an empty flow, ends exploring.
    expect(r.stop).toBe("done");
  });

  it("corrects a name wrong only in its symbols, and replays the real one strictly", async () => {
    const press = (target: object) => ({ tool: "click", input: { target } });
    const { llm } = scripted([
      { tool: "goto", input: { url: "/projects/42" } },
      press(role("button", "delete 42")),
      press({ kind: "text", value: "Delete 42" }),
      press(role("button", "Delete")), // part of the name: refused
      ...insist({ name: "Delete", description: "d" }),
      "DONE",
    ]);
    const { flows } = await explore({ ...at("symbols"), llm, timeout: 500 });
    const real = '🗑 Delete "42"';
    const steps = flows[0]?.draft.steps ?? [];
    expect(steps.slice(1)).toEqual([
      { action: "click", target: role("button", real) },
      { action: "click", target: { kind: "text", value: real } },
    ]);
    const replays = (s: typeof steps) =>
      runFlow({ ...at("symbols-replay"), steps: s, timeout: 500 });
    expect((await replays(steps)).status).toBe("passed");
    const renamed = { kind: "role", value: "button", name: "Delete 42" } as const;
    expect((await replays([...steps, { action: "click", target: renamed }])).status).toBe("failed");
  });

  it("never shows the model a variable's value", async () => {
    const { llm, requests } = scripted([
      { tool: "goto", input: { url: "/login" } },
      {
        tool: "fill",
        input: { target: { kind: "label", value: "Password" }, value: "{{admin_password}}" },
      },
      { tool: "click", input: { target: role("button", "Sign in") } },
      { tool: "wait_for", input: { target: { kind: "role", value: "status" } } },
      ...insist({ name: "Sign in", description: "An admin signs in." }),
      "DONE",
    ]);

    const r = await explore({
      ...at("vars"),
      llm,
      vars: { admin_password: "hunter2-secret" },
    });

    // The page echoed the typed password; the model saw only the variable.
    expect(JSON.stringify(requests)).not.toContain("hunter2-secret");
    expect(JSON.stringify(requests)).toContain("Signed in with {{admin_password}}");
    expect(r.flows[0]?.draft.script).toContain('.fill(vars["admin_password"]);');
  });

  it("records flows that replay in a fresh browser", async () => {
    const { llm } = scripted([
      { tool: "click", input: { target: role("link", "Projects") } },
      { tool: "goto", input: { url: `${env.app.url}/projects?tab=1` } },
      ...insist({ name: "Open projects", description: "d" }),
      "DONE",
    ]);
    const { flows } = await explore({ ...at("replayed"), llm });
    const steps = flows[0]?.draft.steps ?? [];

    const r = await runFlow({ ...at("replay"), steps, timeout: 2_000 });
    expect(r.steps.map((s) => [s.action, s.status])).toEqual([
      ["goto", "passed"],
      ["click", "passed"],
      ["goto", "passed"],
    ]);
    // A path, not this run's address: the next run's app has another one.
    expect(steps[2]).toEqual({ action: "goto", url: "/projects?tab=1" });
  });

  it("records what a person reviewing the draft needs to see, for kept flows only", async () => {
    const projects = { tool: "click", input: { target: role("link", "Projects") } };
    const issue = { title: "Broken", severity: "low", detail: "It broke." };
    const { llm } = scripted([
      projects,
      { tool: "report_issue", input: issue },
      "DONE", // mid-flow: this flow is dropped
      { tool: "click", input: { target: role("link", "Nowhere") } },
      projects,
      ...insist({ name: "Open projects", description: "d" }),
      "DONE",
    ]);
    const { outDir } = at("captured");

    const r = await explore({ ...at("captured"), llm, timeout: 500 });

    const run = r.flows[0]?.run;
    // The refused click is no step of the flow, so the run has none for it.
    expect(run?.steps.map((s) => [s.index, s.action, s.status])).toEqual([
      [1, "goto", "passed"],
      [2, "click", "passed"],
    ]);
    expect(run?.status).toBe("passed");
    const kinds = run?.artifacts.map((a) => a.kind);
    expect(kinds).toEqual(["video", "trace", "har", "log", "screenshot", "screenshot"]);
    for (const a of run?.artifacts ?? []) {
      if (a.kind !== "log") expect((await stat(a.path)).size, a.path).toBeGreaterThan(0);
    }
    // The first flow was dropped, and its recording with it; the issue it
    // found keeps its picture.
    expect((await readdir(outDir)).sort()).toEqual(["explore-002", "issue-001.png"]);
    expect(r.issues[0]?.screenshot).toBe(join(outDir, "issue-001.png"));
  });

  it("starts every flow signed out, as replay does", async () => {
    const signIn = [
      { tool: "goto", input: { url: "/login" } },
      {
        tool: "fill",
        input: { target: { kind: "label", value: "Password" }, value: "x" },
      },
      { tool: "click", input: { target: role("button", "Sign in") } },
      ...insist({ name: "Sign in", description: "d" }),
    ];
    const { llm } = scripted([...signIn, "DONE"]);
    const cookies: number[] = [];
    await explore({
      ...at("signed-out"),
      llm: {
        message: async (purpose, params) => {
          cookies.push((await env.browser.contexts()[0]?.cookies())?.length ?? -1);
          return llm.message(purpose, params);
        },
      },
    });
    // Signing in set the session cookie by the time the flow was finished;
    // the second conversation, the last request, starts without it.
    expect(cookies.slice(-2)).toEqual([1, 0]);
  });

  it("keeps the steps so far, with their screenshots, when time runs out during a model call", async () => {
    const click = { tool: "click", input: { target: role("link", "Projects") } };
    const late = await explore({
      ...at("late"),
      llm: scripted([click, "HANG"]).llm,
      timeLimitMs: 3_000,
    });
    expect(late).toMatchObject({
      stop: "time",
      flows: [{ draft: { name: "Unfinished flow 1" }, run: { status: "passed" } }],
    });
    expect(late.flows[0]?.run.steps.map((s) => [s.action, s.screenshot !== undefined])).toEqual([
      ["goto", true],
      ["click", true],
    ]);
  });

  it("stops at the caps and when the budget is spent, keeping what it found", async () => {
    const click = { tool: "click", input: { target: role("link", "Projects") } };
    const back = { tool: "goto", input: { url: "/" } };
    const finish = insist({ name: "Open projects", description: "d" });
    const issue = {
      tool: "report_issue",
      input: { title: "Broken", severity: "high", detail: "It broke." },
    };

    const capped = await explore({
      ...at("capped"),
      llm: scripted([click, back, click]).llm,
      maxSteps: 2,
      maxFlows: 1,
    });
    expect(capped).toMatchObject({
      stop: "flow_cap",
      flows: [{ draft: { name: "Unfinished flow 1" } }],
    });

    const { llm } = scripted([click, issue, ...finish, "BUDGET"]);
    const spent = await explore({ ...at("spent"), llm });
    expect(spent.stop).toBe("budget");
    expect(spent.flows.map((f) => f.draft.name)).toEqual(["Open projects"]);
    expect(spent.issues).toMatchObject([
      { title: "Broken", severity: "high", url: `${env.app.url}/projects` },
    ]);
  });
});

describe("pageKey", () => {
  it("folds record IDs into one page", () => {
    expect(pageKey("http://a/projects/42?tab=1#x")).toBe("/projects/:id");
    expect(pageKey("http://a/u/0b9e3c1a-1f2e-4c3d-9a8b-7c6d5e4f3a2b/edit")).toBe("/u/:id/edit");
    expect(pageKey("http://a/blog/hello-world")).toBe("/blog/hello-world");
    expect(pageKey("http://a")).toBe("/");
  });
});

describe("flowScript", () => {
  it("reads variables from AUGUST_VARS only when a step uses one", () => {
    const target = { kind: "label" as const, value: "Email" };
    expect(flowScript("a", [{ action: "fill", target, value: "x" }])).not.toContain("AUGUST_VARS");
    const s = flowScript("b", [{ action: "fill", target, value: "user+{{n}}@x.test" }]);
    expect(s).toContain("AUGUST_VARS");
    expect(s).toContain('.fill("user+" + vars["n"] + "@x.test");');
  });
});
