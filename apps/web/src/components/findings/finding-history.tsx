import type { FindingOccurrence } from "@august/shared";
import Link from "next/link";

import { TimeAgo } from "@/components/app/time-ago";
import { focusRing } from "@/components/ui/styles";
import { Table, Td, Th } from "@/components/ui/table";
import { orgPath } from "@/config/routes";
import { findingStatusLabels } from "@/lib/findings";
import { runRef } from "@/lib/runs";

/** Props of {@link FindingHistory}. */
export interface FindingHistoryProps {
  /** The org's slug, for links. */
  org: string;
  history: FindingOccurrence[];
  /** The server's time when they were read. */
  now: number;
}

/** The runs that had a finding, newest first; each leads to its run. */
export function FindingHistory({ org, history, now }: FindingHistoryProps) {
  return (
    <Table caption="Runs with this finding">
      <thead>
        <tr>
          <Th>Run</Th>
          <Th>At the time</Th>
          <Th>Decision</Th>
          <Th>Date</Th>
        </tr>
      </thead>
      <tbody>
        {history.map((h) => (
          <tr key={h.finding_id}>
            <Td>
              <Link
                href={orgPath(org, "runs", h.run_id)}
                className={`rounded-sm font-medium wrap-anywhere hover:underline ${focusRing}`}
              >
                {runRef(h)}
              </Link>
            </Td>
            <Td>{h.is_new ? "New" : "Known"}</Td>
            <Td className="whitespace-nowrap">{findingStatusLabels[h.status]}</Td>
            <Td>
              <TimeAgo iso={h.run_created_at} now={now} />
            </Td>
          </tr>
        ))}
      </tbody>
    </Table>
  );
}
