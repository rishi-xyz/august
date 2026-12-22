import type { FlowVersion } from "@august/shared";
import Link from "next/link";

import { Badge } from "@/components/ui/badge";
import { focusRing } from "@/components/ui/styles";
import { Table, Td, Th } from "@/components/ui/table";
import { orgPath } from "@/config/routes";
import { flowHref, versionLook } from "@/lib/flows";
import { formatDateTime } from "@/lib/format";

/** Props of {@link FlowVersions}. */
export interface FlowVersionsProps {
  /** The org's slug, for links. */
  org: string;
  /** Newest first. */
  versions: FlowVersion[];
  /** The version the page shows. */
  current: FlowVersion;
}

/** A flow's versions; each opens on the same page. */
export function FlowVersions({ org, versions, current }: FlowVersionsProps) {
  return (
    <Table caption="Versions of the flow">
      <thead>
        <tr>
          <Th>Version</Th>
          <Th>Status</Th>
          <Th>Made by</Th>
        </tr>
      </thead>
      <tbody>
        {versions.map((version) => {
          const { label, tone } = versionLook[version.status];
          const origin = versions.find((v) => v.id === version.healed_from);
          return (
            <tr key={version.id} className={version.id === current.id ? "bg-muted" : ""}>
              <Td>
                <Link
                  href={flowHref(org, version.flow_id, version.version)}
                  scroll={false}
                  aria-current={version.id === current.id ? "page" : undefined}
                  className={`rounded-sm font-medium whitespace-nowrap hover:underline ${focusRing}`}
                >
                  Version {version.version}
                </Link>
              </Td>
              <Td>
                <Badge tone={tone}>{label}</Badge>
                {version.approved_at ? (
                  <span className="mt-1 block text-xs text-muted-foreground">
                    Approved {formatDateTime(version.approved_at)}
                  </span>
                ) : null}
              </Td>
              <Td>
                {version.created_from_run_id ? (
                  <Link
                    href={orgPath(org, "runs", version.created_from_run_id)}
                    className={`rounded-sm underline underline-offset-2 ${focusRing}`}
                  >
                    A run
                  </Link>
                ) : (
                  "A run that is gone"
                )}
                {origin ? `, healing version ${String(origin.version)}` : ", exploring"}
                <span className="block text-xs text-muted-foreground">
                  {formatDateTime(version.created_at)}
                </span>
              </Td>
            </tr>
          );
        })}
      </tbody>
    </Table>
  );
}
