import type { Metadata } from "next";
import { Suspense } from "react";

import { PanelSkeleton } from "@/components/app/page-skeleton";
import { InviteForm, InvitesTable } from "@/components/settings/invites-panel";
import { MembersTable } from "@/components/settings/members-table";
import { Panel } from "@/components/ui/page-header";
import { orgPath } from "@/config/routes";
import { serverApi, getOrg } from "@/lib/api/server";
import { can } from "@/lib/rbac";

/** Page title. */
export const metadata: Metadata = { title: "Members" };

async function Members({ params }: Pick<PageProps<"/[org]/settings/members">, "params">) {
  const { me, org } = await getOrg((await params).org);
  const api = await serverApi(orgPath(org.slug, "settings", "members"));
  const manage = can(org, "manage_members");
  const [members, invites] = await Promise.all([
    api.get("/v1/orgs/{org}/members", { path: { org: org.slug } }),
    manage ? api.get("/v1/orgs/{org}/invites", { path: { org: org.slug } }) : Promise.resolve([]),
  ]);
  return (
    <>
      {manage ? (
        <Panel
          title="Invite people"
          description="They get an email with a link that works for 7 days."
        >
          <InviteForm />
        </Panel>
      ) : null}
      <Panel
        title="Members"
        description={
          manage
            ? "Owners and admins change roles and remove members. Only owners manage owners; every org keeps at least one."
            : "Ask an owner or admin to invite people or change roles."
        }
      >
        <MembersTable members={members} selfId={me.user.id} />
      </Panel>
      {manage ? (
        <Panel title="Open invites">
          <InvitesTable invites={invites} now={new Date().toISOString()} />
        </Panel>
      ) : null}
    </>
  );
}

/** `/[org]/settings/members`: members and roles for everyone; invites for those who manage members. */
export default function MembersPage({ params }: PageProps<"/[org]/settings/members">) {
  return (
    <Suspense fallback={<PanelSkeleton />}>
      <Members params={params} />
    </Suspense>
  );
}
