import { describe, expect, it } from "vitest";

import { slugify } from "./slug";

describe("slugify", () => {
  it.each([
    ["Acme", "acme"],
    ["Acme, Inc.", "acme-inc"],
    ["  Crème Brûlée  Labs ", "creme-brulee-labs"],
    ["---", ""],
    ["a".repeat(39) + " b", "a".repeat(39)],
  ])("%j → %j", (name, want) => {
    expect(slugify(name)).toBe(want);
  });
});
