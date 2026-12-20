"use client";

import type { Invite, MemberRole } from "@august/shared";
import { useRef, useState, type SubmitEvent } from "react";

import { useAction, useApi, useOrg } from "@/components/app/session";
import { Alert } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import { Field, fieldIds, Input, Select } from "@/components/ui/field";
import { EmptyState } from "@/components/ui/states";
import { Table, Td, Th } from "@/components/ui/table";
import { formatDate } from "@/lib/format";
import { formText } from "@/lib/forms";
import { assignableRoles, roleDescriptions, roleLabels } from "@/lib/rbac";

/** Props of {@link InviteForm}. */
export interface InviteFormProps {
  /** The role preselected in the picker. */
  defaultRole?: MemberRole;
}

/** Invites an email address with a role (`POST …/invites`); only owners may invite owners. */
export function InviteForm({ defaultRole = "member" }: InviteFormProps) {
  const org = useOrg();
  const api = useApi();
  const { pending, error, run } = useAction();
  const [role, setRole] = useState<MemberRole>(defaultRole);
  const [sentTo, setSentTo] = useState<string | null>(null);
  const form = useRef<HTMLFormElement>(null);

  function submit(event: SubmitEvent<HTMLFormElement>) {
    event.preventDefault();
    const email = formText(event.currentTarget, "email");
    setSentTo(null);
    run(
      () => api.post("/v1/orgs/{org}/invites", { path: { org: org.slug }, body: { email, role } }),
      () => {
        setSentTo(email);
        form.current?.reset();
      },
    );
  }

  return (
    <form ref={form} onSubmit={submit} className="grid gap-4">
      <div className="grid gap-4 sm:grid-cols-[1fr_10rem] sm:items-start">
        <Field id="invite-email" label="Email address">
          <Input
            id="invite-email"
            name="email"
            type="email"
            required
            maxLength={254}
            autoComplete="off"
          />
        </Field>
        <Field id="invite-role" label="Role">
          <Select
            id="invite-role"
            name="role"
            value={role}
            onChange={(event) => {
              setRole(event.target.value as MemberRole);
            }}
            aria-describedby={fieldIds("invite-role").hint}
          >
            {assignableRoles(org.role).map((r) => (
              <option key={r} value={r}>
                {roleLabels[r]}
              </option>
            ))}
          </Select>
        </Field>
      </div>
      <p id={fieldIds("invite-role").hint} className="text-sm text-muted-foreground">
        {roleLabels[role]}: {roleDescriptions[role]}
      </p>
      {error ? (
        <Alert tone="error" requestId={error.requestId}>
          {error.message}
        </Alert>
      ) : null}
      {sentTo ? (
        <Alert tone="success">
          Invite sent to {sentTo}. The link works for 7 days; inviting the same address again sends
          a new one.
        </Alert>
      ) : null}
      <div>
        <Button type="submit" pending={pending}>
          Send invite
        </Button>
      </div>
    </form>
  );
}

/** Props of {@link InvitesTable}. */
export interface InvitesTableProps {
  invites: Invite[];
  /** "Now" for marking expired invites; passed in so server and client agree. */
  now: string;
}

/** Open invites with their role and expiry, each revocable (`DELETE …/invites/{id}`). */
export function InvitesTable({ invites, now }: InvitesTableProps) {
  const org = useOrg();
  const api = useApi();
  const { pending, error, run } = useAction();
  if (invites.length === 0) {
    return (
      <EmptyState
        title="No open invites"
        description="Invites you send appear here until they're accepted."
      />
    );
  }
  return (
    <div className="grid gap-3">
      {error ? (
        <Alert tone="error" requestId={error.requestId}>
          {error.message}
        </Alert>
      ) : null}
      <Table caption="Open invites">
        <thead>
          <tr>
            <Th>Email</Th>
            <Th>Role</Th>
            <Th className="hidden sm:table-cell">Expires</Th>
            <Th>
              <span className="sr-only">Actions</span>
            </Th>
          </tr>
        </thead>
        <tbody>
          {invites.map((invite) => {
            const expired = Date.parse(invite.expires_at) <= Date.parse(now);
            return (
              <tr key={invite.id}>
                <Td className="font-medium break-all">{invite.email}</Td>
                <Td>{roleLabels[invite.role]}</Td>
                <Td className="hidden whitespace-nowrap text-muted-foreground sm:table-cell">
                  {expired ? <Badge tone="blocked">Expired</Badge> : formatDate(invite.expires_at)}
                </Td>
                <Td className="text-right">
                  <ConfirmDialog
                    trigger="Revoke"
                    triggerLabel={`Revoke the invite for ${invite.email}`}
                    pending={pending}
                    title={`Revoke the invite for ${invite.email}?`}
                    description="The link in their email stops working. You can invite them again later."
                    confirmLabel="Revoke invite"
                    onConfirm={() => {
                      run(() =>
                        api.delete("/v1/orgs/{org}/invites/{invite_id}", {
                          path: { org: org.slug, invite_id: invite.id },
                        }),
                      );
                    }}
                  />
                </Td>
              </tr>
            );
          })}
        </tbody>
      </Table>
    </div>
  );
}
