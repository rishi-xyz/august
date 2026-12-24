import { type ChildProcess, spawn } from "node:child_process";
import { once } from "node:events";

import { afterAll, beforeAll, describe, expect, it } from "vitest";

import { useTestEnv } from "../explore/testapp";
import { type ApiResult, argVariants, checkApi } from "./check";
import { fieldVariants } from "./mutate";
import { socketArgs, socketEvent, Traffic, withArgs } from "./traffic";

const env = useTestEnv();
const vars = {
  ann_email: "ann@example.test",
  ann_password: "pw-ann-1",
  bob_email: "bob@example.test",
  bob_password: "pw-bob-1",
};

describe("checkApi", () => {
  let app: ChildProcess;
  let found: ApiResult;

  beforeAll(async () => {
    app = spawn(process.execPath, [new URL("testserver.ts", import.meta.url).pathname], {
      stdio: ["ignore", "pipe", "ignore"],
    });
    const [line] = (await once(app.stdout ?? app, "data")) as [Buffer];
    const baseURL = String(line).trim();
    // What a crawl would do: use the page, with its traffic recorded.
    const traffic = new Traffic(baseURL);
    const page = await env.browser.newPage();
    traffic.watch(page);
    await page.goto(baseURL);
    await page.getByLabel("Email").fill(vars.ann_email);
    await page.getByLabel("Password").fill(vars.ann_password);
    await page.getByRole("button").click();
    await page.getByText("Ready").waitFor();
    await page.close();
    found = await checkApi({ baseURL, traffic, vars, ignorePaths: ["/api/me"] });
  });
  afterAll(() => app.kill());

  const issue = (title: string) => found.issues.find((i) => i.title === title);

  it("finds the faults, and only those", () => {
    expect(found.issues.map((i) => [i.title, i.severity])).toEqual([
      ["GET /api/orders/:id shows one user's data to another", "high"],
      ["POST /api/orders breaks on bad input", "medium"],
      ["PUT /api/rename lets one user change another's data", "high"],
      ["DELETE /api/orders/:id works without signing in", "medium"],
      ["move can stop the whole app", "high"],
    ]);
    expect(issue("POST /api/orders breaks on bad input")).toMatchObject({
      detail: expect.stringContaining("- when `item` is missing: status 500") as string,
      reproduction: { attempts: 1, failures: 1 },
    });
    expect(issue("move can stop the whole app")?.detail).toContain('42["move"');
  });

  it("lists every route with how it went, and why one was not checked", () => {
    expect(Object.fromEntries(found.routes.map((r) => [r.route, r.note ?? r.outcome]))).toEqual({
      "GET /api/orders/:id": "failed",
      "GET /api/notes/:id": "held",
      "GET /api/outline/:id": "held",
      "GET /api/me": "its path is in ignore_paths",
      "POST /api/hint": "held",
      "POST /api/login": "held",
      "POST /api/orders": "failed",
      "PUT /api/rename": "failed",
      "DELETE /api/orders/:id": "failed",
      say: "held",
      move: "failed",
    });
    expect(found.stop).toBe("stopped");
    expect(JSON.stringify(found)).not.toMatch(/pw-(ann|bob)-1|user=/);
  });
});

describe("variants", () => {
  it("change one thing at a time", () => {
    const when = fieldVariants({ name: "Ann", age: 3 }).map((v) => v.when);
    expect(when).toContain("`name` is missing");
    expect(when).toContain("`age` is negative");
    expect(fieldVariants({ name: "Ann", age: 3 })[0]?.value).toEqual({ age: 3 });
    expect(argVariants([{ x: 1 }]).map((v) => v.when)).toContain("`x` is missing");
  });
});

describe("Socket.IO frames", () => {
  it("are read and changed without losing the namespace or acknowledgement", () => {
    const frame = '42/chat,7["say","hi"]';
    expect(socketArgs(frame)).toEqual(["say", "hi"]);
    expect(withArgs(frame, [null])).toBe('42/chat,7["say",null]');
    expect(socketEvent("40")).toBeUndefined();
    expect(socketEvent("42[oops")).toBeUndefined();
  });
});
