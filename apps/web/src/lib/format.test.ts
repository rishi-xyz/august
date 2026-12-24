import { describe, expect, it } from "vitest";

import { formatAgo } from "./format";

const now = Date.parse("2026-12-24T12:00:00Z");

describe("formatAgo", () => {
  it.each([
    ["2026-12-24T12:00:05Z", "just now"],
    ["2026-12-24T11:59:01Z", "just now"],
    ["2026-12-24T11:58:00Z", "2 min ago"],
    ["2026-12-24T09:30:00Z", "2 h ago"],
    ["2026-12-23T11:00:00Z", "1 day ago"],
    ["2026-12-18T11:00:00Z", "6 days ago"],
    ["2026-12-17T11:00:00Z", "Dec 17, 2026"],
  ])("says %s as %s", (iso, text) => {
    expect(formatAgo(iso, now)).toBe(text);
  });
});
