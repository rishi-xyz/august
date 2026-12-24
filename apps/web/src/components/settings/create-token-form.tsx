"use client";

import type { CreatedAPIToken } from "@august/shared";
import { useState, type SubmitEvent } from "react";

import { ActionAlert } from "@/components/app/action-alert";
import { useAction, useApi, useOrg } from "@/components/app/session";
import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { CopyButton } from "@/components/ui/copy-button";
import { Field, Input } from "@/components/ui/field";
import { formLayout } from "@/components/ui/styles";
import { formText } from "@/lib/forms";

/** Creates a runner token (`POST …/tokens`) and shows its secret, once. */
export function CreateTokenForm() {
  const org = useOrg();
  const api = useApi();
  const { pending, error, run } = useAction();
  const [created, setCreated] = useState<CreatedAPIToken | null>(null);

  function submit(event: SubmitEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = event.currentTarget;
    const name = formText(form, "name");
    setCreated(null);
    run(
      async () => {
        setCreated(
          await api.post("/v1/orgs/{org}/tokens", { path: { org: org.slug }, body: { name } }),
        );
      },
      () => {
        form.reset();
      },
    );
  }

  return (
    <div className="grid gap-4">
      <form onSubmit={submit} className={formLayout}>
        <Field id="token-name" label="Name">
          <Input
            id="token-name"
            name="name"
            required
            maxLength={100}
            autoComplete="off"
            placeholder="GitHub Actions"
          />
        </Field>
        <ActionAlert error={error} />
        <div>
          <Button type="submit" pending={pending}>
            Create token
          </Button>
        </div>
      </form>
      {created ? (
        <Alert tone="success" title={`Copy the token ${created.token.name} now`}>
          <div className="grid gap-3">
            <p>
              It isn&apos;t shown again. Store it as a secret of your CI system and pass it to the
              runner as <code className="font-mono">AUGUST_TOKEN</code>.
            </p>
            <code className="rounded-md bg-muted px-2 py-1 font-mono text-xs break-all">
              {created.secret}
            </code>
            <div className="flex flex-wrap gap-2">
              <CopyButton text={created.secret} label="Copy token" />
              <Button
                variant="ghost"
                size="sm"
                onClick={() => {
                  setCreated(null);
                }}
              >
                Done
              </Button>
            </div>
          </div>
        </Alert>
      ) : null}
    </div>
  );
}
