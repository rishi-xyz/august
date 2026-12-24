/**
 * Reads the little Markdown that findings are written in: paragraphs, lists,
 * fenced code and `inline code`. Findings come from the tested app or a model
 * and are untrusted, so links, images and HTML are deliberately not among
 * them: they stay the text they are.
 */

/** A piece of a line: plain text or inline code. */
export interface Span {
  text: string;
  code: boolean;
}

/** A block of a text. */
export type Block =
  | { kind: "paragraph"; spans: Span[] }
  | { kind: "list"; ordered: boolean; items: Span[][] }
  | { kind: "code"; text: string };

const fence = /^\s*```/;
const item = /^\s*(?:([-*])|\d+[.)])\s+(.*)$/;

/** Splits a line at its `inline code`; an unpaired backtick stays text. */
export function spans(line: string): Span[] {
  return line
    .split(/(`[^`]+`)/)
    .filter((part) => part !== "")
    .map((part) =>
      part.length > 2 && part.startsWith("`") && part.endsWith("`")
        ? { text: part.slice(1, -1), code: true }
        : { text: part, code: false },
    );
}

/** The blocks of a text, in order. A fence nobody closed runs to the end. */
export function blocks(text: string): Block[] {
  const out: Block[] = [];
  const lines = text.replaceAll("\r\n", "\n").split("\n");
  let paragraph: string[] = [];
  const endParagraph = () => {
    if (paragraph.length > 0) {
      out.push({ kind: "paragraph", spans: spans(paragraph.join("\n")) });
      paragraph = [];
    }
  };
  for (let i = 0; i < lines.length; i++) {
    const line = lines[i] ?? "";
    const listed = item.exec(line);
    if (fence.test(line)) {
      endParagraph();
      const end = lines.findIndex((l, at) => at > i && fence.test(l));
      const last = end === -1 ? lines.length : end;
      out.push({ kind: "code", text: lines.slice(i + 1, last).join("\n") });
      i = last;
    } else if (listed) {
      endParagraph();
      const ordered = listed[1] === undefined;
      const content = spans(listed[2] ?? "");
      const open = out.at(-1);
      const follows = i > 0 && item.test(lines[i - 1] ?? "");
      if (follows && open?.kind === "list" && open.ordered === ordered) {
        open.items.push(content);
      } else {
        out.push({ kind: "list", ordered, items: [content] });
      }
    } else if (line.trim() === "") {
      endParagraph();
    } else {
      paragraph.push(line);
    }
  }
  endParagraph();
  return out;
}
