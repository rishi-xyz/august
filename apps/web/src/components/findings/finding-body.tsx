import type { Finding } from "@august/shared";

import { SeverityBadge } from "@/components/severity-badge";
import { Badge } from "@/components/ui/badge";
import { InlineText, RichText } from "@/components/ui/rich-text";
import { findingPlace, findingStatusLabels } from "@/lib/findings";
import { stepText } from "@/lib/steps";

/** A finding's severity and whatever else sets it apart: new, flaky, decided on. */
export function FindingBadges({ finding }: { finding: Finding }) {
  return (
    <span className="inline-flex flex-wrap items-center gap-2">
      <SeverityBadge severity={finding.severity} />
      {finding.is_new ? <Badge tone="primary">New</Badge> : null}
      {finding.kind === "flaky" ? <Badge tone="flaky">Flaky</Badge> : null}
      {finding.status === "open" ? null : <Badge>{findingStatusLabels[finding.status]}</Badge>}
    </span>
  );
}

/** A step to reproduce; one that is a flow's Playwright code is said in words. */
function reproText(step: string): string {
  const code = /^`(.+)`$/.exec(step)?.[1];
  const text = code === undefined ? step : stepText({ code });
  return text === code ? step : text;
}

/**
 * What is known about a finding: place, detail, steps and a suggested fix. All
 * of it comes from the tested app or a model, so only its paragraphs, lists and
 * code are formatted ({@link RichText}).
 */
export function FindingBody({ finding }: { finding: Finding }) {
  const place = findingPlace(finding);
  return (
    <div className="grid gap-3 text-sm">
      {place ? <p className="font-mono text-xs wrap-anywhere">{place}</p> : null}
      {finding.detail ? <RichText text={finding.detail} /> : null}
      {finding.repro_steps && finding.repro_steps.length > 0 ? (
        <div className="grid gap-2">
          <h3 className="font-medium">Steps to reproduce</h3>
          <ol className="grid list-decimal gap-1 pl-5">
            {finding.repro_steps.map((step, i) => (
              <li key={i} className="wrap-anywhere">
                <InlineText text={reproText(step)} />
              </li>
            ))}
          </ol>
        </div>
      ) : null}
      {finding.reproduction ? (
        <p className="text-muted-foreground">
          Failed again in {finding.reproduction.failures} of {finding.reproduction.attempts}{" "}
          replays.
        </p>
      ) : null}
      {finding.suggested_fix ? (
        <div className="grid gap-1">
          <h3 className="font-medium">Suggested fix</h3>
          <p className="text-xs text-muted-foreground">
            A suggestion to review. August never applies it.
          </p>
          <pre className="overflow-x-auto rounded-md bg-muted p-3 font-mono text-xs whitespace-pre-wrap">
            {finding.suggested_fix}
          </pre>
        </div>
      ) : null}
    </div>
  );
}
