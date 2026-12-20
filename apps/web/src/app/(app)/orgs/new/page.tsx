import type { Metadata } from "next";
import { Suspense } from "react";

import { AppShell, AppShellSkeleton } from "@/components/app/app-shell";
import { CreateOrgForm } from "@/components/orgs/create-org-form";
import { PageHeader, Panel } from "@/components/ui/page-header";
import { newOrgPath } from "@/config/routes";
import { getMe } from "@/lib/api/server";

/** Page title. */
export const metadata: Metadata = { title: "Create an org" };

async function NewOrg() {
  const me = await getMe(newOrgPath);
  const first = me.orgs.length === 0;
  return (
    <AppShell me={me}>
      <div className="mx-auto grid w-full max-w-xl gap-6">
        <PageHeader
          title={first ? "Create your org" : "Create an org"}
          description="An org holds your repos, runs and findings. Invite your team once it exists; you'll be its owner."
        />
        <Panel title="Org details">
          <CreateOrgForm />
        </Panel>
      </div>
    </AppShell>
  );
}

/** `/orgs/new`: name a new org; the creator becomes its owner (`POST /v1/orgs`). */
export default function NewOrgPage() {
  return (
    <Suspense fallback={<AppShellSkeleton />}>
      <NewOrg />
    </Suspense>
  );
}
