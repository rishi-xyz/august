import { describe, expect, it } from "vitest";

import { loginUrl, safeReturnTo } from "./return-to";

describe("safeReturnTo", () => {
  it.each([
    ["/acme/runs?x=1", "/acme/runs?x=1"],
    ["/invites/accept", "/invites/accept"],
    ["//evil.com", "/app"],
    ["/\\evil.com", "/app"],
    ["https://evil.com", "/app"],
    ["/a\nb", "/app"],
    ["", "/app"],
    [null, "/app"],
    [undefined, "/app"],
  ])("%j → %j", (input, want) => {
    expect(safeReturnTo(input)).toBe(want);
  });
});

describe("loginUrl", () => {
  it("carries a local return path", () => {
    expect(loginUrl("/acme/settings")).toBe("/login?return_to=%2Facme%2Fsettings");
  });
  it("drops anything that would land on the app home anyway", () => {
    expect(loginUrl()).toBe("/login");
    expect(loginUrl("//evil.com")).toBe("/login");
  });
});
