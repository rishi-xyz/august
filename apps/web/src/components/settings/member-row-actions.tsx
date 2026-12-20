"use client";

import type { Member, MemberRole } from "@august/shared";

import { useAction, useApi, useOrg, useSession } from "@/components/app/session";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import { Select } from "@/components/ui/field";
import { appHomePath } from "@/config/routes";
import { assignableRoles, can, canManageRole, roleLabels } from "@/lib/rbac";

/** Props of {@link MemberRoleCell} and {@link MemberRemoveCell}. */
export interface MemberActionProps {
  member: Member;
}

function useMemberAccess(member: Member) {
  const org = useOrg();
  const { user } = useSession();
  const manage = can(org, "manage_members") && canManageRole(org.role, member.role);
  return { org, self: member.user.id === user.id, manage };
}

/**
 * A member's role: a picker for those who may change it (only owners touch
 * owners), plain text otherwise (`PATCH …/members/{user}`).
 */
export function MemberRoleCell({ member }: MemberActionProps) {
  const api = useApi();
  const { org, manage } = useMemberAccess(member);
  const { pending, error, run } = useAction();
  if (!manage) {
    return <span>{roleLabels[member.role]}</span>;
  }
  const id = `role-${member.user.id}`;
  return (
    <div className="grid gap-1">
      <label htmlFor={id} className="sr-only">
        Role of {member.user.name || member.user.email}
      </label>
      <Select
        id={id}
        value={member.role}
        disabled={pending}
        className="h-9 w-32 min-w-32"
        onChange={(event) => {
          const role = event.target.value as MemberRole;
          run(() =>
            api.patch("/v1/orgs/{org}/members/{user_id}", {
              path: { org: org.slug, user_id: member.user.id },
              body: { role },
            }),
          );
        }}
      >
        {assignableRoles(org.role).map((role) => (
          <option key={role} value={role}>
            {roleLabels[role]}
          </option>
        ))}
      </Select>
      {error ? (
        <p role="alert" className="text-xs text-status-failed">
          {error.message}
        </p>
      ) : null}
    </div>
  );
}

/** Removes a member after confirmation (`DELETE …/members/{user}`); leaving is the same call on yourself. */
export function MemberRemoveCell({ member }: MemberActionProps) {
  const api = useApi();
  const { org, self, manage } = useMemberAccess(member);
  const { pending, error, run } = useAction();
  if (!manage) {
    return null;
  }
  const who = member.user.name || member.user.email;
  return (
    <div className="grid justify-items-end gap-1">
      <ConfirmDialog
        trigger={self ? "Leave" : "Remove"}
        triggerLabel={self ? `Leave ${org.name}` : `Remove ${who}`}
        pending={pending}
        title={self ? `Leave ${org.name}?` : `Remove ${who}?`}
        description={
          self
            ? "You'll lose access to this org right away. Someone will have to invite you again."
            : `${who} will lose access to ${org.name} right away. You can invite them again later.`
        }
        confirmLabel={self ? "Leave org" : "Remove member"}
        onConfirm={() => {
          run(
            () =>
              api.delete("/v1/orgs/{org}/members/{user_id}", {
                path: { org: org.slug, user_id: member.user.id },
              }),
            self
              ? () => {
                  window.location.assign(appHomePath);
                }
              : undefined,
          );
        }}
      />
      {error ? (
        <p role="alert" className="text-xs text-status-failed">
          {error.message}
        </p>
      ) : null}
    </div>
  );
}
