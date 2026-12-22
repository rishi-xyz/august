import type { Finding } from "@august/shared";

import { SeverityBadge } from "@/components/severity-badge";
import { Badge } from "@/components/ui/badge";
import { ChevronDownIcon } from "@/components/ui/icons";
import { focusRing } from "@/components/ui/styles";
import { phaseLabels } from "@/lib/runs";

/** Whether a finding is still a problem: open, or acknowledged by someone. */
export function isUnresolved({ status }: Finding): boolean {
  return status === "open" || status === "acknowledged";
}

/** Where a finding is: "src/cart.ts:42", a URL, or nothing. */
function where({ location }: Finding): string {
  if (location?.file) {
    return location.line === undefined
      ? location.file
      : `${location.file}:${String(location.line)}`;
  }
  return location?.url ?? "";
}

/**
 * A run's unresolved findings, most severe first, each opening to its details. All
 * of it comes from the tested app or a model, so it is shown as plain text.
 */
export function RunFindings({ findings }: { findings: Finding[] }) {
  return (
    <ul className="divide-y divide-border rounded-lg border border-border">
      {findings.map((finding) => (
        <li key={finding.id}>
          <details className="group">
            <summary
              className={`flex cursor-pointer list-none flex-wrap items-center gap-x-3 gap-y-1 px-3 py-2.5 text-sm hover:bg-muted/50 ${focusRing}`}
            >
              <ChevronDownIcon className="size-4 shrink-0 -rotate-90 text-muted-foreground group-open:rotate-0" />
              <SeverityBadge severity={finding.severity} />
              <span className="min-w-0 font-medium wrap-anywhere">{finding.title}</span>
              {finding.is_new ? <Badge tone="primary">New</Badge> : null}
              {finding.status === "acknowledged" ? <Badge>Acknowledged</Badge> : null}
              {finding.kind === "flaky" ? <Badge tone="flaky">Flaky</Badge> : null}
              <span className="ml-auto text-xs text-muted-foreground">
                {phaseLabels[finding.phase]}
              </span>
            </summary>
            <div className="grid gap-3 px-3 pt-1 pb-4 text-sm sm:pl-10">
              {where(finding) ? (
                <p className="font-mono text-xs wrap-anywhere">{where(finding)}</p>
              ) : null}
              {finding.detail ? (
                <p className="wrap-anywhere whitespace-pre-wrap">{finding.detail}</p>
              ) : null}
              {finding.repro_steps && finding.repro_steps.length > 0 ? (
                <div>
                  <h3 className="font-medium">Steps to reproduce</h3>
                  <ol className="list-decimal pl-5">
                    {finding.repro_steps.map((step, i) => (
                      <li key={i} className="wrap-anywhere">
                        {step}
                      </li>
                    ))}
                  </ol>
                </div>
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
          </details>
        </li>
      ))}
    </ul>
  );
}
