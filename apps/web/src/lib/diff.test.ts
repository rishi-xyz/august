import { describe, expect, it } from "vitest";

import { diffLines } from "./diff";

/** A diff as text: one sign and line per row. */
const show = (before: string, after: string) =>
  diffLines(before, after).map(
    ({ kind, text }) => ({ same: " ", added: "+", removed: "-" })[kind] + text,
  );

describe("diffLines", () => {
  it.each([
    ["a new file", "", "a\nb\n", ["+a", "+b"]],
    ["no change", "a\nb\n", "a\nb", [" a", " b"]],
    ["a changed line", "a\nb\nc\n", "a\nx\nc\n", [" a", "-b", "+x", " c"]],
    ["an insertion between repeats", "a\na\n", "a\nb\na\n", [" a", "+b", " a"]],
    ["changes apart", "a\nb\nc\nd\n", "b\nc\ne\n", ["-a", " b", " c", "-d", "+e"]],
    ["a removed file", "a\n", "", ["-a"]],
  ])("%s", (_, before, after, want) => {
    expect(show(before, after)).toEqual(want);
  });

  it("stays fast on large, entirely different texts", () => {
    const text = (prefix: string) =>
      Array.from({ length: 5000 }, (_, i) => `${prefix}${String(i)}`).join("\n");
    expect(diffLines(text("a"), text("b"))).toHaveLength(10_000);
  });
});
