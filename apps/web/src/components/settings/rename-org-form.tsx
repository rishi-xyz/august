"use client";

import { useState, type SubmitEvent } from "react";

import { useAction, useApi, useOrg } from "@/components/app/session";
import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Field, fieldIds, Input } from "@/components/ui/field";
import { can } from "@/lib/rbac";

/** Renames the org (`PATCH /v1/orgs/{org}`); read-only for roles without `manage_org`. */
export function RenameOrgForm() {
  const org = useOrg();
  const api = useApi();
  const { pending, error, run } = useAction();
  const [name, setName] = useState(org.name);
  const [saved, setSaved] = useState(false);
  const allowed = can(org, "manage_org");

  function submit(event: SubmitEvent<HTMLFormElement>) {
    event.preventDefault();
    setSaved(false);
    run(
      () => api.patch("/v1/orgs/{org}", { path: { org: org.slug }, body: { name: name.trim() } }),
      () => {
        setSaved(true);
      },
    );
  }

  return (
    <form onSubmit={submit} className="grid gap-4">
      <Field
        id="org-name"
        label="Org name"
        hint={
          allowed ? "Shown in the dashboard and in emails." : "Only an owner can rename the org."
        }
      >
        <Input
          id="org-name"
          name="name"
          required
          maxLength={100}
          value={name}
          disabled={!allowed}
          onChange={(event) => {
            setName(event.target.value);
            setSaved(false);
          }}
          aria-describedby={fieldIds("org-name").hint}
        />
      </Field>
      {error ? (
        <Alert tone="error" requestId={error.requestId}>
          {error.message}
        </Alert>
      ) : null}
      {saved ? <Alert tone="success">Saved.</Alert> : null}
      {allowed ? (
        <div>
          <Button type="submit" size="sm" pending={pending} disabled={name.trim() === org.name}>
            Save
          </Button>
        </div>
      ) : null}
    </form>
  );
}
