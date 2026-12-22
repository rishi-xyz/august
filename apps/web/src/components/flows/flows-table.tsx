import type { Flow, Repo } from "@august/shared";
import Link from "next/link";

import { outcomeLook } from "@/components/runs/outcome-look";
import { flowModes } from "@/components/runs/run-flows";
import { Badge } from "@/components/ui/badge";
import { focusRing } from "@/components/ui/styles";
import { Table, Td, Th } from "@/components/ui/table";
import { orgPath } from "@/config/routes";
import { flowHref } from "@/lib/flows";
import { formatDateTime } from "@/lib/format";

/** Props of {@link FlowsTable}. */
export interface FlowsTableProps {
  /** The org's slug, for links. */
  org: string;
  flows: Flow[];
  repos: Repo[];
}

/** The org's flows: which version runs replay, what waits for review, and how the last play went. */
export function FlowsTable({ org, flows, repos }: FlowsTableProps) {
  return (
    <Table caption="Flows">
      <thead>
        <tr>
          <Th>Flow</Th>
          <Th>Replayed</Th>
          <Th>To review</Th>
          <Th>Last result</Th>
        </tr>
      </thead>
      <tbody>
        {flows.map((flow) => (
          <tr key={flow.id} className="hover:bg-muted/50">
            <Td className="min-w-48">
              <Link
                href={flowHref(org, flow.id)}
                className={`rounded-sm font-medium wrap-anywhere hover:underline ${focusRing}`}
              >
                {flow.name}
              </Link>
              <span className="block text-xs text-muted-foreground">
                {repos.find((r) => r.id === flow.repo_id)?.full_name ?? "A removed repository"}
                {flow.smoke ? " · smoke test" : ""}
              </span>
            </Td>
            <Td className="whitespace-nowrap">
              {flow.approved_version === undefined ? (
                <span className="text-muted-foreground">None</span>
              ) : (
                `v${String(flow.approved_version)}`
              )}
            </Td>
            <Td>
              {flow.pending_review > 0 ? (
                <Badge tone="primary">{flow.pending_review} to review</Badge>
              ) : (
                <span className="text-muted-foreground">–</span>
              )}
            </Td>
            <Td>
              <LastResult org={org} last={flow.last_run} />
            </Td>
          </tr>
        ))}
      </tbody>
    </Table>
  );
}

function LastResult({ org, last }: { org: string; last: Flow["last_run"] }) {
  if (!last) {
    return <span className="text-muted-foreground">Not played yet</span>;
  }
  const { label, tone } = outcomeLook[last.status];
  return (
    <Link
      href={orgPath(org, "runs", last.run_id, "flows", last.flow_run_id)}
      className={`grid justify-items-start gap-1 rounded-sm ${focusRing}`}
    >
      <Badge tone={tone}>{label}</Badge>
      <span className="text-xs text-muted-foreground">
        {flowModes[last.mode]} v{last.version}, {formatDateTime(last.created_at)}
      </span>
    </Link>
  );
}
