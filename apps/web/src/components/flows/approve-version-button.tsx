"use client";

import type { FlowVersion } from "@august/shared";

import { ActionAlert } from "@/components/app/action-alert";
import { useAction, useApi, useOrg } from "@/components/app/session";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";

/** Props of {@link ApproveVersionButton}. */
export interface ApproveVersionButtonProps {
  version: FlowVersion;
  /** The number of the approved version it replaces, if there is one. */
  replaces: number | undefined;
}

/** Approves a version for replay after asking (`POST …/versions/{version}/approve`). */
export function ApproveVersionButton({ version, replaces }: ApproveVersionButtonProps) {
  const api = useApi();
  const org = useOrg();
  const { pending, error, run } = useAction();
  return (
    <div className="grid justify-items-start gap-2">
      <ConfirmDialog
        trigger="Approve as a test"
        triggerVariant="primary"
        title={`Approve version ${String(version.version)}?`}
        description={
          replaces === undefined
            ? "Every run then replays it when a change may affect it, and reports a finding when it fails."
            : `Runs then replay it instead of version ${String(replaces)}, which is retired and can't be approved again.`
        }
        confirmLabel="Approve"
        confirmVariant="primary"
        pending={pending}
        onConfirm={() => {
          run(() =>
            api.post("/v1/orgs/{org}/flows/{flow_id}/versions/{version}/approve", {
              path: { org: org.slug, flow_id: version.flow_id, version: version.version },
            }),
          );
        }}
      />
      <ActionAlert error={error} />
    </div>
  );
}
