import type { Finding } from "@august/shared";

import { FindingBadges, FindingBody } from "@/components/findings/finding-body";
import { ButtonLink } from "@/components/ui/button-link";
import { ChevronDownIcon } from "@/components/ui/icons";
import { flushInPanel, focusRing } from "@/components/ui/styles";
import { orgPath } from "@/config/routes";
import { phaseLabels } from "@/lib/runs";

/** Props of {@link RunFindings}. */
export interface RunFindingsProps {
  /** The org's slug, for links. */
  org: string;
  findings: Finding[];
}

/** A run's unresolved findings, most severe first, each opening to its details. */
export function RunFindings({ org, findings }: RunFindingsProps) {
  return (
    <ul className={`divide-y divide-border ${flushInPanel}`}>
      {findings.map((finding) => (
        <li key={finding.id}>
          <details className="group">
            <summary
              className={`flex cursor-pointer list-none flex-wrap items-center gap-x-3 gap-y-1 px-4 py-2.5 text-sm hover:bg-muted/50 sm:px-5 ${focusRing}`}
            >
              <ChevronDownIcon className="size-4 shrink-0 -rotate-90 text-muted-foreground group-open:rotate-0" />
              <span className="min-w-0 font-medium wrap-anywhere">{finding.title}</span>
              <FindingBadges finding={finding} />
              <span className="ml-auto text-xs text-muted-foreground">
                {phaseLabels[finding.phase]}
              </span>
            </summary>
            <div className="grid gap-3 px-4 pt-1 pb-4 sm:pr-5 sm:pl-12">
              <FindingBody finding={finding} />
              <div>
                <ButtonLink
                  href={orgPath(org, "findings", finding.id)}
                  variant="secondary"
                  size="sm"
                >
                  Evidence and history
                </ButtonLink>
              </div>
            </div>
          </details>
        </li>
      ))}
    </ul>
  );
}
