import type { Member } from "@august/shared";

import { Badge } from "@/components/ui/badge";
import { Table, Td, Th } from "@/components/ui/table";
import { formatDate } from "@/lib/format";

import { MemberRemoveCell, MemberRoleCell } from "./member-row-actions";

/** Props of {@link MembersTable}. */
export interface MembersTableProps {
  members: Member[];
  /** The signed-in user's id, to mark their own row. */
  selfId: string;
}

/** The org's members with their roles; role changes and removal for those allowed. */
export function MembersTable({ members, selfId }: MembersTableProps) {
  return (
    <Table caption="Members">
      <thead>
        <tr>
          <Th>Member</Th>
          <Th>Role</Th>
          <Th className="hidden sm:table-cell">Joined</Th>
          <Th>
            <span className="sr-only">Actions</span>
          </Th>
        </tr>
      </thead>
      <tbody>
        {members.map((member) => (
          <tr key={member.user.id}>
            <Td>
              <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
                <span className="font-medium wrap-anywhere">
                  {member.user.name || member.user.email}
                </span>
                {member.user.id === selfId ? <Badge tone="primary">You</Badge> : null}
              </div>
              {member.user.name ? (
                <div className="text-xs wrap-anywhere text-muted-foreground">
                  {member.user.email}
                </div>
              ) : null}
            </Td>
            <Td>
              <MemberRoleCell member={member} />
            </Td>
            <Td className="hidden whitespace-nowrap text-muted-foreground sm:table-cell">
              {formatDate(member.joined_at)}
            </Td>
            <Td className="text-right">
              <MemberRemoveCell member={member} />
            </Td>
          </tr>
        ))}
      </tbody>
    </Table>
  );
}
