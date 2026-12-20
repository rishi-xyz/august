/**
 * Role and capability checks for showing, hiding or disabling UI. The API is
 * the authority (backend/internal/rbac); these only mirror it so people are
 * not offered actions that would be refused (.docs/04-frontend/auth-and-rbac.md).
 */
import type { Capability, MemberRole, Org } from "@august/shared";

/** Roles from most to least powerful; the order of role pickers. */
export const roles: readonly MemberRole[] = ["owner", "admin", "member", "viewer"];

/** Display names of the roles. */
export const roleLabels: Record<MemberRole, string> = {
  owner: "Owner",
  admin: "Admin",
  member: "Member",
  viewer: "Viewer",
};

/** One-line explanation of each role, for pickers (the matrix in auth-and-rbac.md). */
export const roleDescriptions: Record<MemberRole, string> = {
  owner: "Everything, including billing, deleting the org and managing owners.",
  admin: "Repos, config, secrets, runner tokens, members and invites.",
  member: "Trigger and cancel runs, triage findings, approve flows.",
  viewer: "Read-only access to runs, findings, flows and trends.",
};

/** Whether the caller's role in `org` grants `capability` (from `GET /v1/me` or `GET /v1/orgs/{org}`). */
export function can(org: Pick<Org, "capabilities">, capability: Capability): boolean {
  return org.capabilities.includes(capability);
}

/**
 * The roles `actor` may give someone: only an owner grants Owner
 * (rbac.CanAssign). Needs `manage_members` as well; check {@link can} first.
 */
export function assignableRoles(actor: MemberRole): MemberRole[] {
  return actor === "owner" ? [...roles] : roles.filter((r) => r !== "owner");
}

/** Whether `actor` may change or remove a member who holds `target`: only owners touch owners. */
export function canManageRole(actor: MemberRole, target: MemberRole): boolean {
  return target !== "owner" || actor === "owner";
}
