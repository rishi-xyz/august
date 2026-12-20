/**
 * Shared test data for dashboard tests (dry.md: test setup lives in
 * test/fixtures). Shapes come from the generated API types; values are literal.
 */
import type { Capability, Me, Member, MemberRole, Org } from "@august/shared";
import type { ReactNode } from "react";

import { SessionProvider } from "@/components/app/session";

/** Capabilities per role, written out from the matrix in .docs/04-frontend/auth-and-rbac.md. */
export const capabilitiesByRole: Record<MemberRole, Capability[]> = {
  owner: [
    "view",
    "operate_runs",
    "triage",
    "manage_repos",
    "manage_members",
    "manage_tokens",
    "manage_org",
  ],
  admin: ["view", "operate_runs", "triage", "manage_repos", "manage_members", "manage_tokens"],
  member: ["view", "operate_runs", "triage"],
  viewer: ["view"],
};

/** The org "acme" as seen by a caller with `role`. */
export function orgAs(role: MemberRole): Org {
  return {
    id: "00000000-0000-7000-8000-000000000001",
    slug: "acme",
    name: "Acme",
    plan: "free",
    role,
    capabilities: capabilitiesByRole[role],
  };
}

/** The signed-in test user. */
export const ada = {
  id: "00000000-0000-7000-8000-0000000000a1",
  email: "ada@example.com",
  name: "Ada Lovelace",
};

/** `GET /v1/me` for {@link ada}, a member of acme with `role`. */
export function meAs(role: MemberRole): Me {
  return { user: ada, orgs: [orgAs(role)], csrf_token: "csrf-test-token" };
}

/** A member of acme. */
export function member(id: string, email: string, role: MemberRole): Member {
  return { user: { id, email, name: "" }, role, joined_at: "2026-12-01T09:00:00Z" };
}

/** Wraps `children` in the session context the dashboard layout provides, as `role` in acme. */
export function withSession(role: MemberRole, children: ReactNode) {
  const me = meAs(role);
  return (
    <SessionProvider
      value={{ user: me.user, orgs: me.orgs, csrfToken: me.csrf_token }}
      org={orgAs(role)}
    >
      {children}
    </SessionProvider>
  );
}
