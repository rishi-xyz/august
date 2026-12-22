import { diffLines, type DiffLine } from "@/lib/diff";

const styles: Record<DiffLine["kind"], { sign: string; className: string }> = {
  same: { sign: " ", className: "" },
  added: { sign: "+", className: "bg-status-passed/10" },
  removed: { sign: "-", className: "bg-status-failed/10" },
};

const elements = { same: "span", added: "ins", removed: "del" } as const;

/** Props of {@link CodeDiff}. */
export interface CodeDiffProps {
  /** Names the diff for screen readers, e.g. the file's path. */
  label: string;
  before: string;
  after: string;
}

/** A unified line diff. Signs and `ins`/`del` carry the meaning; colour only repeats it. */
export function CodeDiff({ label, before, after }: CodeDiffProps) {
  return (
    <pre
      aria-label={label}
      // Scrollable, so it has to be reachable by keyboard.
      tabIndex={0}
      className="max-h-128 overflow-auto rounded-lg border border-border bg-background py-2 font-mono text-xs leading-5"
    >
      <code className="block w-max min-w-full">
        {diffLines(before, after).map((line, i) => {
          const { sign, className } = styles[line.kind];
          const Line = elements[line.kind];
          return (
            <Line key={i} className={`block px-3 no-underline ${className}`}>
              <span className="mr-3 text-muted-foreground select-none">{sign}</span>
              {line.text}
              {"\n"}
            </Line>
          );
        })}
      </code>
    </pre>
  );
}
