import { describe, expect, it } from "vitest";

import { aVersion } from "../../test/fixtures/flows";

import { comparedWith, defaultVersion, exportHref, flowHref } from "./flows";

const v1 = aVersion(1, { status: "retired" });
const v2 = aVersion(2, { status: "approved", healed_from: "v1" });
const v3 = aVersion(3);
const v4 = aVersion(4, { status: "healed", healed_from: "v1" });

describe("defaultVersion", () => {
  it("prefers what waits for review, then the approved version, then the newest", () => {
    expect(defaultVersion([v4, v3, v2, v1])).toBe(v4);
    expect(defaultVersion([v2, v1])).toBe(v2);
    expect(defaultVersion([v1])).toBe(v1);
    expect(defaultVersion([])).toBeUndefined();
  });
});

describe("comparedWith", () => {
  it("is the healed version, or for a draft the approved one it would replace", () => {
    const all = [v4, v3, v2, v1];
    expect(comparedWith(v4, all)).toBe(v1);
    expect(comparedWith(v3, all)).toBe(v2);
    expect(comparedWith(v2, all)).toBe(v1);
    expect(comparedWith(v1, all)).toBeUndefined();
    expect(comparedWith(v3, [v3])).toBeUndefined();
  });
});

describe("links", () => {
  it("lead to a version's page and its download", () => {
    expect(flowHref("acme", "f1")).toBe("/acme/flows/f1");
    expect(flowHref("acme", "f1", 2)).toBe("/acme/flows/f1?version=2");
    expect(exportHref("acme", v2)).toBe(`/api/v1/orgs/acme/flows/${v2.flow_id}/versions/2/export`);
  });
});
