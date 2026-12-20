import { notFound } from "next/navigation";
import { Suspense } from "react";

import { PageSkeleton } from "@/components/app/page-skeleton";
import { PageHeader } from "@/components/ui/page-header";
import { EmptyState } from "@/components/ui/states";
import { orgNav } from "@/config/nav";

async function UpcomingSection({ params }: Pick<PageProps<"/[org]/[section]">, "params">) {
  const { section } = await params;
  const item = orgNav.find((entry) => entry.segment === section);
  if (!item) {
    notFound();
  }
  return (
    <>
      <PageHeader title={item.label} />
      <EmptyState
        icon={<item.icon className="size-6" />}
        title={`${item.label} isn't available yet`}
        description="This part of the dashboard is still being built. Members, invites and sessions are ready under Settings."
      />
    </>
  );
}

/**
 * A sidebar section whose page isn't built yet (Runs, Findings, … arrive in
 * checklist 5.3–5.6). A section's own folder (`runs/page.tsx`) takes
 * precedence over this dynamic route, so building one needs no change here;
 * delete this folder once every section in `orgNav` has its page. Anything
 * that isn't a sidebar section stays a 404.
 */
export default function UpcomingSectionPage({ params }: PageProps<"/[org]/[section]">) {
  return (
    <Suspense fallback={<PageSkeleton />}>
      <UpcomingSection params={params} />
    </Suspense>
  );
}
