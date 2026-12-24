import { stat } from "node:fs/promises";
import { join } from "node:path";

import { describe, expect, it } from "vitest";

import { useTestEnv } from "../explore/testapp";
import { sample } from "./controls";
import { crawl } from "./crawl";

const env = useTestEnv();

const run = (dir: string, more: object = {}) =>
  crawl({
    browser: env.browser,
    baseURL: `${env.app.url}/shop`,
    outDir: join(env.dir, dir),
    timeout: 500,
    ...more,
  });

describe("crawl", () => {
  it("tries every control once, and reports what broke with the steps that show it", async () => {
    const r = await run("all");
    const got = Object.fromEntries(
      r.controls.map((c) => [
        `${c.role} ${c.name}`,
        c.note ? `${c.outcome}: ${c.note}` : c.outcome,
      ]),
    );
    expect(got).toEqual({
      "textbox Coupon": "worked",
      "combobox Size": "worked",
      "button 🛒 Add": "worked",
      "button Idle": "no_effect",
      "button Covered": "failed: something covers it (<div>)",
      "button Boom": "worked",
      "button Save": "worked",
      "button + (Apples 0)": "worked",
      "button + (Pears 0)": "worked",
      "link Elsewhere": "skipped: leads outside the app",
      "link Lost": "worked",
      // Only there once the coupon is typed and Add pressed.
      "button Check out": "worked",
    });
    expect(r.stop).toBe("done");
    expect(r.pages).toEqual(["/shop", "/lost"]);

    expect(r.issues.map((i) => [i.title, i.severity, i.reproduction.failures])).toEqual([
      ["Uncaught error: boom", "medium", 1],
      ["POST /api/save answered 500", "high", 1],
      ["A link leads to a missing page: /lost", "medium", 1],
    ]);
    const boom = r.issues.find((i) => i.title.includes("boom"));
    expect(boom?.steps[0]).toEqual({ action: "goto", url: "/shop" });
    expect(boom?.detail).toContain('getByRole("button", { name: "Boom", exact: true }).click()');
    expect((await stat(boom?.screenshot ?? "")).size).toBeGreaterThan(0);
  });

  it("waits for the app's answer before it looks at what a click did", async () => {
    const r = await run("slow", { baseURL: `${env.app.url}/slow` });
    expect(r.controls.map((c) => [c.name, c.note ?? c.outcome])).toEqual([
      ["Enter", "worked"],
      ["Inside", "worked"],
    ]);
  });

  it("tries what is in a drawer once it is open, and not while it is closed", async () => {
    const r = await run("drawer", { baseURL: `${env.app.url}/drawer` });
    expect(r.controls.map((c) => [c.name, c.note ?? c.outcome])).toEqual([
      ["Menu", "worked"],
      ["Inbox", "worked"],
    ]);
  });

  it("stops on time, even on the way back to a control", async () => {
    const start = Date.now();
    const r = await run("late", { timeLimitMs: 1500 });
    expect(Date.now() - start).toBeLessThan(10_000);
    expect(r.stop).toBe("time");
    const late = r.controls.filter((c) => c.outcome === "skipped" && c.note === "time ran out");
    expect(late.length).toBeGreaterThan(0);
    expect(r.controls.filter((c) => c.note === "the crawl could not get back to it")).toEqual([]);
  });

  it("stops in time, leaves ignored paths alone and lists what it did not try", async () => {
    const r = await run("ignored", { ignorePaths: ["/lo*"], maxControls: 2 });
    expect(r.stop).toBe("cap");
    const note = (name: string) => r.controls.find((c) => c.name === name)?.note;
    expect(note("Lost")).toBe("its path is in ignore_paths");
    expect(note("Boom")).toBe("the crawl reached its limit");
  });

  it("says when the app does not open", async () => {
    const r = await run("closed", { baseURL: "http://127.0.0.1:9/" });
    expect(r).toMatchObject({
      controls: [],
      error: expect.stringContaining("page.goto") as string,
    });
  });

  it("signs in with a test user's variables and never tells their values", async () => {
    const vars = { admin_email: "admin@example.test", admin_password: "hunter2-secret" };
    const r = await run("login", { baseURL: `${env.app.url}/login`, vars });
    expect(r.controls.map((c) => [c.name, c.outcome])).toEqual([
      ["Password", "worked"],
      ["Sign in", "worked"],
    ]);
    expect(JSON.stringify(r)).not.toContain("hunter2-secret");
  });
});

describe("sample", () => {
  it("fits the field", () => {
    const f = { type: "text", hint: "", max: 0, min: "" };
    expect(sample({ ...f, max: 3 }, {})).toBe("Tes");
    expect(sample({ ...f, type: "number", min: "5" }, {})).toBe("5");
    expect(sample({ ...f, hint: "user_email" }, {})).toBe("test@example.com");
    expect(sample({ ...f, hint: "user_email" }, { admin_email: "a@b.c" })).toBe("{{admin_email}}");
  });
});
