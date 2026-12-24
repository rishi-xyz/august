import { readFile, stat } from "node:fs/promises";
import { join } from "node:path";

import { strFromU8, unzipSync } from "fflate";
import { describe, expect, it } from "vitest";

import type { Step } from "../explore/steps";
import { useTestEnv } from "../explore/testapp";
import { blurScript } from "./capture";
import { runFlow } from "./run";
import { scrubText } from "./scrub";

const env = useTestEnv();

const SECRET = "Hunter2 secret!";
/** Forms the secret takes in artifacts: as typed, URL-encoded, form-posted. */
const SECRET_FORMS = [SECRET, "Hunter2%20secret!", "Hunter2+secret%21"];

/** All text in a file, or in every entry of a zip. */
async function textOf(path: string): Promise<string> {
  const data = new Uint8Array(await readFile(path));
  if (!path.endsWith(".zip")) return strFromU8(data);
  return Object.values(unzipSync(data))
    .map((d) => strFromU8(d, true))
    .join("\n");
}

const status = { kind: "role" as const, value: "status" };

describe("runFlow", () => {
  it("uses a page that holds the pointer and draws slowly, as a 3D view does", async () => {
    const r = await runFlow({
      browser: env.browser,
      baseURL: env.app.url,
      steps: [
        { action: "goto", url: "/view" },
        { action: "click", target: { kind: "css", value: "canvas" } },
        { action: "click", target: { kind: "role", value: "button", name: "Menu" } },
        { action: "assert_text", target: status, text: "Menu open" },
      ],
      vars: {},
      timeout: 150,
      outDir: join(env.dir, "view"),
    });
    expect(r.steps.map((s) => s.error ?? s.status)).toEqual(Array(4).fill("passed"));
  });

  it("captures every artifact without the test user's secrets", async () => {
    const steps: Step[] = [
      { action: "goto", url: "/login" },
      { action: "fill", target: { kind: "label", value: "Password" }, value: "{{pw}}" },
      { action: "click", target: { kind: "role", value: "button", name: "Sign in" } },
      { action: "assert_text", target: status, text: "Signed in with" },
      { action: "goto", url: "/projects" },
    ];
    const out = join(env.dir, "pass");

    const r = await runFlow({
      browser: env.browser,
      baseURL: env.app.url,
      steps,
      vars: { pw: SECRET },
      outDir: out,
      maskSelectors: ["[data-sensitive]"],
    });

    expect(r.status).toBe("passed");
    expect(r.steps.map((s) => s.status)).toEqual(Array(5).fill("passed"));
    expect(r.steps[1]?.code).toBe(
      'await page.getByLabel("Password", { exact: true }).fill(vars["pw"]);',
    );
    const kinds = r.artifacts.map((a) => a.kind);
    expect(kinds.filter((k) => k === "screenshot")).toHaveLength(5);
    for (const a of r.artifacts) expect((await stat(a.path)).size, a.path).toBeGreaterThan(0);

    const texts = await Promise.all(
      ["network.har", "console.log", "trace.zip"].map((f) => textOf(join(out, f))),
    );
    for (const t of texts) {
      for (const form of SECRET_FORMS) expect(t).not.toContain(form);
      expect(t).not.toContain("session-cookie-value");
    }
    // The secret was there to scrub: the login request's body, as {{pw}}.
    expect(texts.join("\n")).toContain("{{pw}}");
    expect(texts[1]).toContain("[log] projects page ready");
  });

  it("stops at a failing step and skips the rest", async () => {
    const steps: Step[] = [
      { action: "goto", url: "/projects" },
      { action: "assert_text", target: status, text: "never shown" },
      { action: "click", target: { kind: "testId", value: "create-project" } },
    ];

    const r = await runFlow({
      browser: env.browser,
      baseURL: env.app.url,
      steps,
      outDir: join(env.dir, "fail"),
      timeout: 500,
    });

    expect(r.status).toBe("failed");
    expect(r.steps.map((s) => s.status)).toEqual(["passed", "failed", "skipped"]);
    expect(r.steps[1]?.error).toBeTruthy();
    expect(r.steps[1]?.screenshot).toBeTruthy();
    expect(r.steps[2]?.screenshot).toBeUndefined();
  });
});

describe("scrubText", () => {
  it("redacts cookies and secret headers in HAR-shaped JSON", () => {
    const har = JSON.stringify({
      log: {
        entries: [
          {
            request: {
              headers: [
                { name: "Cookie", value: "sid=abc" },
                { name: "Accept", value: "text/html" },
              ],
              cookies: [{ name: "sid", value: "abc" }],
              postData: { text: "pw=s%3Dcret" },
            },
          },
        ],
      },
    });
    const out = scrubText(har, { pw: "s=cret" });
    expect(out).not.toContain("abc");
    expect(out).toContain("text/html");
    expect(out).toContain("pw={{pw}}");
  });

  it("handles JSON lines and plain text", () => {
    const lines = `{"headers":[{"name":"authorization","value":"Bearer t"}]}\nnot json s"q\n{"x":"s\\"q"}`;
    const out = scrubText(lines, { v: 's"q' });
    expect(out.split("\n")).toEqual([
      '{"headers":[{"name":"authorization","value":"[redacted]"}]}',
      "not json {{v}}",
      '{"x":"{{v}}"}',
    ]);
  });
});

describe("blurScript", () => {
  it("embeds the selectors as a string", () => {
    expect(blurScript(['[data-x="a"]'])).toContain(
      JSON.stringify('[data-x="a"] { filter: blur(12px) !important; }'),
    );
  });
});
