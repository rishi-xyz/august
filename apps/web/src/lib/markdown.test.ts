import { describe, expect, it } from "vitest";

import { blocks, spans } from "./markdown";

describe("spans", () => {
  it("splits inline code from text and keeps an unpaired backtick", () => {
    expect(spans("Run `npm t` now")).toEqual([
      { text: "Run ", code: false },
      { text: "npm t", code: true },
      { text: " now", code: false },
    ]);
    expect(spans("a ` b")).toEqual([{ text: "a ` b", code: false }]);
  });
});

describe("blocks", () => {
  it("reads paragraphs, code and lists in order", () => {
    const text = "It failed:\n\n```text\na\n\nb\n```\n- one\n- two\n\n1. first";
    expect(blocks(text).map((b) => b.kind)).toEqual(["paragraph", "code", "list", "list"]);
    expect(blocks(text)[1]).toEqual({ kind: "code", text: "a\n\nb" });
    expect(blocks(text)[2]).toMatchObject({
      ordered: false,
      items: [{ length: 1 }, { length: 1 }],
    });
  });

  it("runs a fence nobody closed to the end", () => {
    expect(blocks("```\na\nb")).toEqual([{ kind: "code", text: "a\nb" }]);
  });

  it("keeps links and HTML as text", () => {
    const line = "[x](javascript:alert(1)) <b>hi</b>";
    expect(blocks(line)).toEqual([{ kind: "paragraph", spans: [{ text: line, code: false }] }]);
  });
});
