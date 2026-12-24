import type { Metadata } from "next";
import { Suspense } from "react";

import { PanelSkeleton } from "@/components/app/page-skeleton";
import { ModelsForm } from "@/components/settings/models-form";
import { ModelsInUse } from "@/components/settings/models-in-use";
import { Panel } from "@/components/ui/page-header";
import { EmptyState } from "@/components/ui/states";
import { orgPath } from "@/config/routes";
import { getOrg, serverApi } from "@/lib/api/server";
import { can } from "@/lib/rbac";

/** Page title. */
export const metadata: Metadata = { title: "AI models" };

async function Models({ params }: Pick<PageProps<"/[org]/settings/models">, "params">) {
  const { org } = await getOrg((await params).org);
  if (!can(org, "manage_repos")) {
    return (
      <EmptyState
        title="You can't choose the AI models"
        description="Ask an owner or admin of this org to."
      />
    );
  }
  const api = await serverApi(orgPath(org.slug, "settings", "models"));
  const settings = await api.get("/v1/orgs/{org}/models", { path: { org: org.slug } });
  return (
    <>
      {/* The key drops check results that belong to earlier settings. */}
      <ModelsInUse key={settings.updated_at} settings={settings} />
      <Panel
        title={settings.own ? "Your provider" : "Use your own provider"}
        description="Cloud runs send page text, screenshots and findings to the provider you choose, and parts of your manifest files when they propose an august.yml. Check that its terms suit your app."
      >
        <ModelsForm settings={settings} />
      </Panel>
    </>
  );
}

/** `/[org]/settings/models`: whose AI models the org's cloud runs use. */
export default function ModelsPage({ params }: PageProps<"/[org]/settings/models">) {
  return (
    <Suspense fallback={<PanelSkeleton />}>
      <Models params={params} />
    </Suspense>
  );
}
