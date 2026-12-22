/** What the flow library works out from a flow's versions. */
import type { Flow, FlowVersion, paths } from "@august/shared";

import type { Tone } from "@/components/ui/badge";
import { browserApiBase } from "@/config/api";
import { orgPath } from "@/config/routes";
import { expandPath } from "@/lib/api/client";

/** How each version status looks. */
export const versionLook: Record<FlowVersion["status"], { label: string; tone: Tone }> = {
  draft: { label: "Draft", tone: "queued" },
  healed: { label: "Healed", tone: "flaky" },
  approved: { label: "Approved", tone: "passed" },
  retired: { label: "Retired", tone: "canceled" },
};

/** Whether a version waits for someone to approve it. */
export function awaitsReview(version: FlowVersion): boolean {
  return version.status === "draft" || version.status === "healed";
}

/** The version a flow's page opens on: the newest to review, else the approved one, else the newest. */
export function defaultVersion(versions: FlowVersion[]): FlowVersion | undefined {
  return (
    versions.find(awaitsReview) ?? versions.find((v) => v.status === "approved") ?? versions[0]
  );
}

/**
 * The version to compare `version` with: the one it healed, or, while it
 * waits for review, the approved one it would replace. Undefined when there
 * is none.
 */
export function comparedWith(
  version: FlowVersion,
  versions: FlowVersion[],
): FlowVersion | undefined {
  return (
    versions.find((v) => v.id === version.healed_from) ??
    (awaitsReview(version) ? versions.find((v) => v.status === "approved") : undefined)
  );
}

/** A flow's page, on one of its versions when given. */
export function flowHref(org: string, flowId: Flow["id"], version?: number): string {
  const path = orgPath(org, "flows", flowId);
  return version === undefined ? path : `${path}?version=${String(version)}`;
}

const exportRoute =
  "/v1/orgs/{org}/flows/{flow_id}/versions/{version}/export" satisfies keyof paths;

/** Where the browser downloads a version as a Playwright Test file. */
export function exportHref(org: string, version: FlowVersion): string {
  return (
    browserApiBase +
    expandPath(exportRoute, { org, flow_id: version.flow_id, version: String(version.version) })
  );
}
