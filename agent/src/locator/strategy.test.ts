import { describe, expect, it } from "vitest";

import { pickBestLocator, type LocatorCandidate } from "./strategy";

const role: LocatorCandidate = { kind: "role", value: "button", name: "Save", matchCount: 1 };
const testId: LocatorCandidate = { kind: "testId", value: "save-btn", matchCount: 1 };
const css: LocatorCandidate = { kind: "css", value: "form > button.primary", matchCount: 1 };

describe("pickBestLocator", () => {
  it("prefers the most semantic unique candidate", () => {
    expect(pickBestLocator([css, testId, role])).toBe(role);
  });

  it("skips candidates that are not unique", () => {
    expect(pickBestLocator([{ ...role, matchCount: 3 }, css, testId])).toBe(testId);
  });

  it("returns undefined when nothing is unique", () => {
    expect(
      pickBestLocator([
        { ...role, matchCount: 0 },
        { ...css, matchCount: 2 },
      ]),
    ).toBeUndefined();
  });

  it("returns undefined for no candidates", () => {
    expect(pickBestLocator([])).toBeUndefined();
  });
});
