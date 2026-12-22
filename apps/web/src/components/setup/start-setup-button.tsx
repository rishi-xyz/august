"use client";

import { useAction, useApi, useOrg } from "@/components/app/session";
import { Alert } from "@/components/ui/alert";
import { Button, type ButtonVariant } from "@/components/ui/button";

/** Props of {@link StartSetupButton}. */
export interface StartSetupButtonProps {
  repoId: string;
  label: string;
  variant?: ButtonVariant;
}

/** Asks August to read the repository and propose an august.yml (`POST …/repos/{repo}/setup`). */
export function StartSetupButton({ repoId, label, variant = "primary" }: StartSetupButtonProps) {
  const api = useApi();
  const org = useOrg();
  const { pending, error, run } = useAction();
  return (
    <div className="grid justify-items-start gap-3">
      <Button
        size="sm"
        variant={variant}
        pending={pending}
        onClick={() => {
          run(() =>
            api.post("/v1/orgs/{org}/repos/{repo_id}/setup", {
              path: { org: org.slug, repo_id: repoId },
            }),
          );
        }}
      >
        {label}
      </Button>
      {error ? (
        <Alert tone="error" requestId={error.requestId}>
          {error.message}
        </Alert>
      ) : null}
    </div>
  );
}
