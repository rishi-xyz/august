import type { Metadata } from "next";
import { Suspense } from "react";

import { PanelSkeleton } from "@/components/app/page-skeleton";
import { PlanBadge } from "@/components/settings/plan-badge";
import { ButtonLink } from "@/components/ui/button-link";
import { Panel } from "@/components/ui/page-header";
import { EmptyState } from "@/components/ui/states";
import { getOrg } from "@/lib/api/server";
import { can } from "@/lib/rbac";

/** Page title. */
export const metadata: Metadata = { title: "Billing" };

async function Billing({ params }: Pick<PageProps<"/[org]/settings/billing">, "params">) {
  const { org } = await getOrg((await params).org);
  if (!can(org, "manage_org")) {
    return (
      <EmptyState
        title="Only owners see billing"
        description="Ask an owner of this org about it."
      />
    );
  }
  return (
    <Panel
      title="Plan"
      description="Paying for a plan isn't possible here yet, and nothing is charged."
      actions={
        <ButtonLink href="/#pricing" variant="secondary" size="sm">
          Compare plans
        </ButtonLink>
      }
    >
      <p className="flex items-center gap-2 text-sm">
        {org.name} is on <PlanBadge plan={org.plan} />
      </p>
    </Panel>
  );
}

/** `/[org]/settings/billing`: the org's plan; a placeholder until billing is built (checklist phase 7). */
export default function BillingPage({ params }: PageProps<"/[org]/settings/billing">) {
  return (
    <Suspense fallback={<PanelSkeleton />}>
      <Billing params={params} />
    </Suspense>
  );
}
