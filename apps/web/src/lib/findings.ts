/** What the findings pages work out from a finding: labels, place, groups. */
import type { Finding, FindingKind, FindingStatus, InboxFinding } from "@august/shared";

/** The heading of each kind, in the order they are shown. */
export const kindLabels: Record<FindingKind, string> = {
  blocker: "Blockers",
  bug: "Bugs",
  security: "Security",
  flaky: "Flaky",
  quality: "Quality",
  info: "Info",
};

/** The name shown for each status. */
export const findingStatusLabels: Record<FindingStatus, string> = {
  open: "Open",
  acknowledged: "Acknowledged",
  not_a_bug: "Not a bug",
  fixed: "Fixed",
};

/** Whether a finding is still a problem: open, or acknowledged by someone. */
export function isUnresolved({ status }: Finding): boolean {
  return status === "open" || status === "acknowledged";
}

/** Where a finding is: "src/cart.ts:42", a URL, or nothing. */
export function findingPlace({ location }: Finding): string {
  if (location?.file) {
    return location.line === undefined
      ? location.file
      : `${location.file}:${String(location.line)}`;
  }
  return location?.url ?? "";
}

/** Findings of one kind. */
export interface FindingGroup {
  kind: FindingKind;
  findings: InboxFinding[];
}

/** Groups findings by kind, keeping each group's order; empty kinds are left out. */
export function groupByKind(findings: InboxFinding[]): FindingGroup[] {
  return (Object.keys(kindLabels) as FindingKind[])
    .map((kind) => ({ kind, findings: findings.filter((f) => f.finding.kind === kind) }))
    .filter((group) => group.findings.length > 0);
}
