import type { Run } from "@august/shared";
import Link from "next/link";

import { TimeAgo } from "@/components/app/time-ago";
import { StatusPill } from "@/components/status-pill";
import { focusRing } from "@/components/ui/styles";
import { Table, Td, Th } from "@/components/ui/table";
import { orgPath } from "@/config/routes";
import { formatCost } from "@/lib/format";
import { runRef } from "@/lib/runs";

import { RunElapsed } from "./run-elapsed";

const triggers: Record<Run["trigger"], string> = {
  pull_request: "Pull request",
  push: "Push",
  manual: "Manual",
};

/** Props of {@link RunsTable}. */
export interface RunsTableProps {
  /** The org's slug, for links. */
  org: string;
  runs: Run[];
  /** The server's time when the runs were read. */
  now: number;
}

/** One page of runs, newest first; each row leads to its run. */
export function RunsTable({ org, runs, now }: RunsTableProps) {
  return (
    <Table caption="Runs">
      <thead>
        <tr>
          <Th>Status</Th>
          <Th>Run</Th>
          <Th className="hidden sm:table-cell">Trigger</Th>
          <Th className="text-right">New findings</Th>
          <Th className="hidden text-right sm:table-cell">Time</Th>
          <Th className="hidden text-right md:table-cell">Cost</Th>
          <Th className="hidden text-right sm:table-cell">Started</Th>
        </tr>
      </thead>
      <tbody>
        {runs.map((run) => (
          <tr key={run.id} className="hover:bg-muted/50">
            <Td>
              <StatusPill status={run.status} />
            </Td>
            <Td>
              <Link
                href={orgPath(org, "runs", run.id)}
                className={`rounded-sm font-medium hover:underline ${focusRing}`}
              >
                {run.repo_full_name} · {runRef(run)}
              </Link>
              <span className="block font-mono text-xs text-muted-foreground">
                {run.pr_number === undefined ? "" : `${run.branch} · `}
                {run.head_sha.slice(0, 7)}
              </span>
              <span className="block text-xs text-muted-foreground sm:hidden">
                <TimeAgo iso={run.created_at} now={now} />
              </span>
            </Td>
            <Td className="hidden whitespace-nowrap sm:table-cell">
              {run.dry_run ? "Dry run" : triggers[run.trigger]}
              {run.mode === "selfhosted" ? (
                <span className="block text-xs text-muted-foreground">Self-hosted</span>
              ) : null}
            </Td>
            <Td className="text-right whitespace-nowrap tabular-nums">
              {run.new_findings > 0 ? (
                <span className="font-semibold">{run.new_findings}</span>
              ) : (
                <span className="text-muted-foreground">0</span>
              )}
              {run.findings > run.new_findings ? (
                <span className="text-muted-foreground"> of {run.findings}</span>
              ) : null}
            </Td>
            <Td className="hidden text-right sm:table-cell">
              <RunElapsed run={run} now={now} />
            </Td>
            <Td className="hidden text-right tabular-nums md:table-cell">
              {formatCost(run.cost_usd)}
            </Td>
            <Td className="hidden text-right text-muted-foreground sm:table-cell">
              <TimeAgo iso={run.created_at} now={now} />
            </Td>
          </tr>
        ))}
      </tbody>
    </Table>
  );
}
