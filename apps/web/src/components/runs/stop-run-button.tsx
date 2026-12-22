"use client";

import { useAction, useApi, useOrg } from "@/components/app/session";
import { Alert } from "@/components/ui/alert";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";

/** Stops a run after asking (`POST …/runs/{run}/cancel`). */
export function StopRunButton({ runId }: { runId: string }) {
  const api = useApi();
  const org = useOrg();
  const { pending, error, run } = useAction();
  return (
    <div className="grid justify-items-end gap-2">
      <ConfirmDialog
        trigger="Stop run"
        triggerVariant="secondary"
        title="Stop this run?"
        description="It ends as canceled, without results. You can start a new run at any time."
        confirmLabel="Stop run"
        pending={pending}
        onConfirm={() => {
          run(() =>
            api.post("/v1/orgs/{org}/runs/{run_id}/cancel", {
              path: { org: org.slug, run_id: runId },
            }),
          );
        }}
      />
      {error ? (
        <Alert tone="error" requestId={error.requestId}>
          {error.message}
        </Alert>
      ) : null}
    </div>
  );
}
