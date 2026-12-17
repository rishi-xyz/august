import { join } from "node:path";

import { describe, expect, it } from "vitest";

import type { Step } from "../explore/steps";
import type { Target } from "../explore/target";
import { useTestEnv } from "../explore/testapp";
import { lastUserBlocks, scripted, type Reply } from "../llm/scripted";
import { runFlow } from "./run";

const env = useTestEnv();

const broken: Target = { kind: "testId", value: "create-btn-old" };
const createSteps: Step[] = [
  { action: "goto", url: "/projects" },
  { action: "fill", target: { kind: "label", value: "Project name" }, value: "Beta" },
  { action: "click", target: broken },
  {
    action: "assert_text",
    target: { kind: "role", value: "status" },
    text: "Project created: Beta",
  },
];
const retarget = (target: Target): Reply => ({ tool: "retarget", input: { target } });
const createButton: Target = { kind: "role", value: "button", name: "Create" };

/** Runs steps with healing by a model scripted with replies. */
async function run(name: string, steps: Step[], replies: Reply[], vars = {}) {
  const { llm, requests } = scripted(replies);
  const r = await runFlow({
    browser: env.browser,
    baseURL: env.app.url,
    steps,
    outDir: join(env.dir, name),
    timeout: 500,
    heal: llm,
    vars,
  });
  return { r, requests };
}

describe("healing", () => {
  it("replaces a target that no longer matches and reports the healed version", async () => {
    const { r, requests } = await run("healed", createSteps, [retarget(createButton)]);

    expect(r.status).toBe("passed");
    expect(r.steps[2]).toMatchObject({ status: "passed", healedFrom: broken });
    expect(r.steps[2]?.code).toBe(
      'await page.getByRole("button", { name: "Create", exact: true }).click();',
    );
    expect(r.healed?.[2]).toEqual({ action: "click", target: createButton });
    expect(r.healed?.filter((_, i) => i !== 2)).toEqual(createSteps.filter((_, i) => i !== 2));
    expect(requests).toHaveLength(1);
    expect(JSON.stringify(requests[0])).toContain('page.getByTestId(\\"create-btn-old\\")');
  });

  it("feeds a failing proposal back and tries again", async () => {
    const { r, requests } = await run("retry", createSteps, [
      retarget({ kind: "role", value: "button", name: "Delete" }),
      retarget(createButton),
    ]);

    expect(r.status).toBe("passed");
    expect(requests).toHaveLength(2);
    const fed = lastUserBlocks(requests[1] ?? {}).find((b) => b.type === "tool_result");
    expect(fed).toMatchObject({ is_error: true });
    expect(fed?.content).toContain("matches 2 elements");
  });

  it("never heals an assertion, and runs without a model when nothing breaks", async () => {
    const steps: Step[] = [
      { action: "goto", url: "/projects" },
      { action: "assert_visible", target: { kind: "testId", value: "gone" } },
    ];
    const { r, requests } = await run("assertion", steps, [retarget(createButton)]);

    expect(r.status).toBe("failed");
    expect(r.healed).toBeUndefined();
    expect(requests).toHaveLength(0);
  });

  it("fails the step when the model gives up, without showing it variables", async () => {
    const steps: Step[] = [
      { action: "goto", url: "/login" },
      { action: "fill", target: { kind: "label", value: "Passwort" }, value: "{{pw}}" },
    ];
    const giveUp: Reply = { tool: "give_up", input: { reason: "no such field" } };
    const { r, requests } = await run("give-up", steps, [giveUp], { pw: "Pa55-secret" });

    expect(r.status).toBe("failed");
    expect(r.steps[1]?.error).toContain("healing failed: the model gave up: no such field");
    expect(JSON.stringify(requests)).not.toContain("Pa55-secret");
    expect(JSON.stringify(requests)).toContain('vars[\\"pw\\"]');
  });
});
