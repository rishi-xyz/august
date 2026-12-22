import type { Metadata } from "next";
import { Suspense } from "react";

import { PanelSkeleton } from "@/components/app/page-skeleton";
import { CreateTokenForm } from "@/components/settings/create-token-form";
import { TokensTable } from "@/components/settings/tokens-table";
import { Panel } from "@/components/ui/page-header";
import { EmptyState } from "@/components/ui/states";
import { orgPath } from "@/config/routes";
import { getOrg, serverApi } from "@/lib/api/server";
import { can } from "@/lib/rbac";

/** Page title. */
export const metadata: Metadata = { title: "Runners" };

async function Runners({ params }: Pick<PageProps<"/[org]/settings/runners">, "params">) {
  const { org } = await getOrg((await params).org);
  if (!can(org, "manage_tokens")) {
    return (
      <EmptyState
        title="You can't manage runner tokens"
        description="Ask an owner or admin of this org for one."
      />
    );
  }
  const api = await serverApi(orgPath(org.slug, "settings", "runners"));
  const tokens = await api.get("/v1/orgs/{org}/tokens", { path: { org: org.slug } });
  return (
    <>
      <Panel
        title="Create a runner token"
        description="With a token, the self-hosted runner sends its results to this dashboard. A token can only add runs of this org's repositories: it reads nothing."
      >
        <CreateTokenForm />
      </Panel>
      <Panel title="Runner tokens">
        <TokensTable tokens={tokens} />
      </Panel>
    </>
  );
}

/** `/[org]/settings/runners`: API tokens for self-hosted runners. */
export default function RunnersPage({ params }: PageProps<"/[org]/settings/runners">) {
  return (
    <Suspense fallback={<PanelSkeleton />}>
      <Runners params={params} />
    </Suspense>
  );
}
