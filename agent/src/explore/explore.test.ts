import type { Server } from "node:http";

import { afterAll, beforeAll, beforeEach, describe, expect, it } from "vitest";
import { chromium, type Browser, type Page } from "playwright";

import { gatewayLLM, type LLM } from "../llm/gateway";
import { explore, TOOLS } from "./explore";
import { pageKey } from "./graph";
import { flowScript } from "./steps";
import { startTestApp } from "./testapp";

let browser: Browser;
let app: { url: string; server: Server };
let page: Page;

beforeAll(async () => {
  [browser, app] = await Promise.all([chromium.launch(), startTestApp()]);
});
afterAll(async () => {
  await browser.close();
  app.server.close();
});
beforeEach(async () => {
  page = await browser.newPage();
  return () => page.close();
});

type Reply = { tool: string; input: unknown } | "DONE" | "BUDGET";

/**
 * A model that answers with replies in order, behind the real gateway
 * client; "BUDGET" answers 403 like a gateway whose run budget is spent.
 * It keeps every request body.
 */
function scripted(replies: Reply[]): { llm: LLM; requests: Record<string, unknown>[] } {
  const requests: Record<string, unknown>[] = [];
  let n = 0;
  const fetch = (_: string | URL | Request, init?: RequestInit) => {
    requests.push(JSON.parse(init?.body as string) as Record<string, unknown>);
    const r = replies[n++] ?? "DONE";
    if (r === "BUDGET") {
      return Promise.resolve(Response.json({ detail: "budget spent" }, { status: 403 }));
    }
    const content =
      r === "DONE"
        ? [{ type: "text", text: "DONE" }]
        : [{ type: "tool_use", id: `toolu_${String(n)}`, name: r.tool, input: r.input }];
    const stop = r === "DONE" ? "end_turn" : "tool_use";
    const usage = { input_tokens: 1, output_tokens: 1 };
    const msg = {
      id: `msg_${String(n)}`,
      type: "message",
      role: "assistant",
      model: "m",
      content,
      stop_reason: stop,
      usage,
    };
    return Promise.resolve(Response.json(msg));
  };
  const models = { explore: "m", heal: "m", judge: "m", triage: "m" };
  return {
    llm: gatewayLLM({ apiURL: "http://gw", runID: "r", token: "t", models, fetch }),
    requests,
  };
}

/** The tool results and text the agent sent in request i's last message. */
function lastUserBlocks(
  req: Record<string, unknown>,
): { type: string; content?: string; text?: string; is_error?: boolean }[] {
  const msgs = req.messages as { content: { type: string }[] }[];
  return msgs.at(-1)?.content ?? [];
}

const role = (value: string, name: string) => ({ kind: "role", value, name });

describe("explore", () => {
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

    const r = await explore({ page, baseURL: app.url, llm, timeout: 2_000 });

    expect(r.stop).toBe("done");
    expect(r.flows).toHaveLength(1);
    const flow = r.flows[0];
    expect(flow?.name).toBe("Create a project");
    // The text target was upgraded to the element's test ID; the invalid
    // assertion (empty role name) was refused and not recorded.
    expect(flow?.steps.map((s) => s.action)).toEqual(["click", "fill", "click", "assert_text"]);
    expect(flow?.steps[2]).toEqual({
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

    const r = await explore({ page, baseURL: app.url, llm, timeout: 300 });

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

  it("never shows the model a variable's value", async () => {
    const { llm, requests } = scripted([
      { tool: "goto", input: { url: "/login" } },
      {
        tool: "fill",
        input: { target: { kind: "label", value: "Password" }, value: "{{admin_password}}" },
      },
      { tool: "click", input: { target: role("button", "Sign in") } },
      { tool: "wait_for", input: { target: { kind: "role", value: "status" } } },
      { tool: "finish_flow", input: { name: "Sign in", description: "An admin signs in." } },
      "DONE",
    ]);

    const r = await explore({
      page,
      baseURL: app.url,
      llm,
      vars: { admin_password: "hunter2-secret" },
    });

    // The page echoed the typed password; the model saw only the variable.
    expect(JSON.stringify(requests)).not.toContain("hunter2-secret");
    expect(JSON.stringify(requests)).toContain("Signed in with {{admin_password}}");
    expect(r.flows[0]?.script).toContain('.fill(vars["admin_password"]);');
  });

  it("stops at the caps and when the budget is spent, keeping what it found", async () => {
    const click = { tool: "click", input: { target: role("link", "Projects") } };
    const back = { tool: "goto", input: { url: "/" } };
    const finish = { tool: "finish_flow", input: { name: "Open projects", description: "d" } };
    const issue = {
      tool: "report_issue",
      input: { title: "Broken", severity: "high", detail: "It broke." },
    };

    const capped = await explore({
      page,
      baseURL: app.url,
      llm: scripted([click, back, click]).llm,
      maxSteps: 2,
      maxFlows: 1,
    });
    expect(capped).toMatchObject({ stop: "flow_cap", flows: [] });

    const { llm } = scripted([click, issue, finish, "BUDGET"]);
    const spent = await explore({ page, baseURL: app.url, llm });
    expect(spent.stop).toBe("budget");
    expect(spent.flows.map((f) => f.name)).toEqual(["Open projects"]);
    expect(spent.issues).toMatchObject([
      { title: "Broken", severity: "high", url: `${app.url}/projects` },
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
