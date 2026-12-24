import type { Metadata } from "next";
import { Suspense } from "react";

import { PanelSkeleton } from "@/components/app/page-skeleton";
import { PlanBadge } from "@/components/settings/plan-badge";
import { RenameOrgForm } from "@/components/settings/rename-org-form";
import { Badge } from "@/components/ui/badge";
import { Panel } from "@/components/ui/page-header";
import { getOrg } from "@/lib/api/server";
import { roleDescriptions, roleLabels } from "@/lib/rbac";

/** Page title. */
export const metadata: Metadata = { title: "Settings" };

async function GeneralSettings({ params }: Pick<PageProps<"/[org]/settings">, "params">) {
  const { org } = await getOrg((await params).org);
  return (
    <>
      <Panel title="General">
        <RenameOrgForm />
      </Panel>
      <Panel title="About this org">
        <dl className="grid gap-4 text-sm sm:grid-cols-3">
          <div className="grid content-start gap-1">
            <dt className="text-muted-foreground">URL</dt>
            <dd className="font-mono">/{org.slug}</dd>
          </div>
          <div className="grid content-start gap-1">
            <dt className="text-muted-foreground">Plan</dt>
            <dd>
              <PlanBadge plan={org.plan} />
            </dd>
          </div>
          <div className="grid content-start gap-1">
            <dt className="text-muted-foreground">Your role</dt>
            <dd className="grid gap-1">
              <span>
                <Badge>{roleLabels[org.role]}</Badge>
              </span>
              <span className="text-muted-foreground">{roleDescriptions[org.role]}</span>
            </dd>
          </div>
        </dl>
      </Panel>
    </>
  );
}

/**
 * `/[org]/settings`: the org's name, URL, plan and the caller's role. The URL
 * is read inside Suspense, so the tabs around it stay in the shared prefetch.
 */
export default function GeneralSettingsPage({ params }: PageProps<"/[org]/settings">) {
  return (
    <Suspense fallback={<PanelSkeleton />}>
      <GeneralSettings params={params} />
    </Suspense>
  );
}
