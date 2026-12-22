import { describe, expect, it } from "vitest";

import { parseHar } from "./har";

describe("parseHar", () => {
  it("lists requests, leaving out entries that aren't any", () => {
    const entries = [
      { request: { method: "GET", url: "/a" }, response: { status: 200 }, time: 12.5 },
      { request: { method: "POST", url: "/b" }, response: { status: -1 }, time: "soon" },
      { request: { method: 1 } },
      null,
    ];
    expect(parseHar(JSON.stringify({ log: { entries } }))).toEqual([
      { method: "GET", url: "/a", status: 200, time: 12.5 },
      { method: "POST", url: "/b", status: 0, time: 0 },
    ]);
  });

  it.each(["", "{", "null", "[]", '{"log":{"entries":{}}}'])("refuses %j", (text) => {
    expect(parseHar(text)).toBeNull();
  });
});
