import { Suspense } from "react";

import { AppShell, AppShellSkeleton } from "@/components/app/app-shell";
import { getOrg } from "@/lib/api/server";

async function OrgFrame({ params, children }: LayoutProps<"/[org]">) {
  const { org: slug } = await params;
  const { me, org } = await getOrg(slug);
  return (
    <AppShell me={me} org={org}>
      {children}
    </AppShell>
  );
}

/**
 * The dashboard shell for every `/[org]/…` page: loads the session once and
 * renders the top bar, sidebar and session context around the page. The
 * shell streams in behind a skeleton (Cache Components: session reads are
 * request-time).
 */
export default function OrgLayout(props: LayoutProps<"/[org]">) {
  return (
    <Suspense fallback={<AppShellSkeleton />}>
      <OrgFrame {...props} />
    </Suspense>
  );
}
