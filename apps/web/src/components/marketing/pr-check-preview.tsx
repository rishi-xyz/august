import type { CSSProperties } from "react";

import { samplePrCheck, site, type SamplePhaseStatus } from "@/content/marketing";

import { FailedIcon, PassedIcon, PullRequestIcon, ShieldIcon } from "@/components/ui/icons";

/** Milliseconds between rows of the load sequence. */
const REVEAL_STEP_MS = 140;

const statusLabel: Record<SamplePhaseStatus, string> = { passed: "Passed", failed: "Failed" };

function revealStyle(index: number): CSSProperties {
  return { animationDelay: `${String(index * REVEAL_STEP_MS)}ms` };
}

function StatusMark({ status }: { status: SamplePhaseStatus }) {
  const Glyph = status === "passed" ? PassedIcon : FailedIcon;
  const color = status === "passed" ? "text-status-passed" : "text-status-failed";
  return (
    <>
      <Glyph className={`size-5 shrink-0 ${color}`} />
      <span className="sr-only">{statusLabel[status]}:</span>
    </>
  );
}

/**
 * An illustrative PR report: the checks August posts and its comment with a
 * suggested (never pushed) fix. Static HTML; the rows arrive in one short
 * load sequence that respects reduced motion.
 */
export function PrCheckPreview() {
  const { phases, finding } = samplePrCheck;
  return (
    <figure className="w-full">
      <div className="overflow-hidden rounded-xl border border-border bg-card shadow-xl shadow-foreground/5">
        <div className="flex items-start gap-3 border-b border-border px-5 py-4">
          <PullRequestIcon className="mt-0.5 size-5 shrink-0 text-status-passed" />
          <div className="min-w-0">
            <p className="font-semibold">
              {samplePrCheck.pullRequest}{" "}
              <span className="font-normal text-muted-foreground">#{samplePrCheck.pullNumber}</span>
            </p>
            <p className="mt-0.5 text-sm text-muted-foreground">
              {site.name} checked commit <code className="font-mono">{samplePrCheck.commit}</code>
            </p>
          </div>
        </div>

        <ol className="divide-y divide-border" aria-label="Checks">
          {phases.map((phase, i) => (
            <li
              key={phase.name}
              className="flex animate-check-in items-center gap-3 px-5 py-3 text-sm"
              style={revealStyle(i)}
            >
              <StatusMark status={phase.status} />
              <span className="shrink-0 font-medium">{phase.name}</span>
              <span className="ml-auto text-right text-muted-foreground">{phase.summary}</span>
            </li>
          ))}
        </ol>

        <div
          className="animate-check-in border-t border-border bg-background px-5 py-5"
          style={revealStyle(phases.length)}
        >
          <p className="flex items-center gap-2 text-sm text-muted-foreground">
            <span className="font-semibold text-foreground">{site.name}</span> commented
          </p>
          <p className="mt-3 flex items-start gap-2 font-medium">
            <StatusMark status="failed" />
            {finding.title}
          </p>
          <p className="mt-1 pl-7 text-sm text-muted-foreground">{finding.step}</p>
          <ul className="mt-3 flex flex-wrap gap-2 pl-7" aria-label="Evidence">
            {finding.evidence.map((item) => (
              <li
                key={item}
                className="rounded-md border border-border px-2 py-0.5 text-xs text-muted-foreground"
              >
                {item}
              </li>
            ))}
          </ul>

          <div className="mt-4 overflow-hidden rounded-lg border border-border">
            <p className="border-b border-border bg-muted px-3 py-1.5 font-mono text-xs text-muted-foreground">
              {finding.fixFile}
            </p>
            <pre className="overflow-x-auto py-2 font-mono text-xs leading-6">
              <code className="block min-w-max">
                <span className="block bg-status-failed/10 px-3">
                  <span className="sr-only">Remove: </span>
                  <span aria-hidden="true">- </span>
                  {finding.fixRemoved}
                </span>
                <span className="block bg-status-passed/10 px-3">
                  <span className="sr-only">Add: </span>
                  <span aria-hidden="true">+ </span>
                  {finding.fixAdded}
                </span>
              </code>
            </pre>
          </div>
          <p className="mt-3 flex items-center gap-2 text-sm text-muted-foreground">
            <ShieldIcon className="size-4 shrink-0 text-primary" />
            {finding.fixNote}
          </p>
        </div>
      </div>
      <figcaption className="mt-3 text-center text-sm text-muted-foreground">
        {samplePrCheck.caption}
      </figcaption>
    </figure>
  );
}
