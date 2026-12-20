import { describe, expect, it } from "vitest";

import { describeUserAgent } from "../settings/sessions-table";

import { isActivePath } from "./org-nav";
import { initials } from "./user-menu";

describe("isActivePath", () => {
  it("matches the page and pages below it, not prefixes of other names", () => {
    expect(isActivePath("/acme/runs", "/acme/runs")).toBe(true);
    expect(isActivePath("/acme/runs/123", "/acme/runs")).toBe(true);
    expect(isActivePath("/acme/runsx", "/acme/runs")).toBe(false);
  });
});

describe("initials", () => {
  it("uses the name, else the email", () => {
    expect(initials({ name: "Ada Lovelace", email: "ada@example.com" })).toBe("AL");
    expect(initials({ name: "", email: "grace.hopper@example.com" })).toBe("GH");
  });
});

describe("describeUserAgent", () => {
  it.each([
    ["Mozilla/5.0 (X11; Linux x86_64; rv:133.0) Gecko/20100101 Firefox/133.0", "Firefox on Linux"],
    [
      "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36",
      "Chrome on macOS",
    ],
    ["curl/8.5.0", "curl"],
    [undefined, "Unknown device"],
  ])("%j → %j", (ua, want) => {
    expect(describeUserAgent(ua)).toBe(want);
  });
});
