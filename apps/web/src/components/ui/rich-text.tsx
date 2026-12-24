import { blocks, spans, type Span } from "@/lib/markdown";

function Spans({ of }: { of: Span[] }) {
  return of.map(({ text, code }, i) =>
    code ? (
      <code key={i} className="rounded-sm bg-muted px-1 py-0.5 font-mono text-xs">
        {text}
      </code>
    ) : (
      <span key={i}>{text}</span>
    ),
  );
}

/** One line of untrusted text with its `inline code` set apart. */
export function InlineText({ text }: { text: string }) {
  return <Spans of={spans(text)} />;
}

/** Untrusted Markdown as paragraphs, lists and code; nothing in it can link, load or run (lib/markdown.ts). */
export function RichText({ text }: { text: string }) {
  return (
    <div className="grid max-w-3xl gap-3 wrap-anywhere">
      {blocks(text).map((block, i) => {
        if (block.kind === "code") {
          return (
            <pre
              key={i}
              className="rounded-md bg-muted p-3 font-mono text-xs leading-5 whitespace-pre-wrap"
            >
              {block.text}
            </pre>
          );
        }
        if (block.kind === "paragraph") {
          return (
            <p key={i} className="whitespace-pre-wrap">
              <Spans of={block.spans} />
            </p>
          );
        }
        const List = block.ordered ? "ol" : "ul";
        return (
          <List
            key={i}
            className={`grid gap-1 pl-5 ${block.ordered ? "list-decimal" : "list-disc"}`}
          >
            {block.items.map((of, at) => (
              <li key={at}>
                <Spans of={of} />
              </li>
            ))}
          </List>
        );
      })}
    </div>
  );
}
