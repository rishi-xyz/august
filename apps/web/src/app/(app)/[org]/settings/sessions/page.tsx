import type { Metadata } from "next";
import { Suspense } from "react";

import { PanelSkeleton } from "@/components/app/page-skeleton";
import { SessionsTable } from "@/components/settings/sessions-table";
import { Panel } from "@/components/ui/page-header";
import { orgPath } from "@/config/routes";
import { serverApi } from "@/lib/api/server";

/** Page title. */
export const metadata: Metadata = { title: "Sessions" };

async function Sessions({ params }: Pick<PageProps<"/[org]/settings/sessions">, "params">) {
  const { org } = await params;
  const api = await serverApi(orgPath(org, "settings", "sessions"));
  const sessions = await api.get("/v1/me/sessions");
  return <SessionsTable sessions={sessions} />;
}

/** `/[org]/settings/sessions`: where the user is signed in, with revoke (sessions are per user, not per org). */
export default function SessionsPage({ params }: PageProps<"/[org]/settings/sessions">) {
  return (
    <Panel
      title="Your sessions"
      description="Every browser signed in to your account, across all your orgs. Sessions end after 30 days without use."
    >
      <Suspense fallback={<PanelSkeleton />}>
        <Sessions params={params} />
      </Suspense>
    </Panel>
  );
}
