import { redirect } from "next/navigation";
import { Suspense } from "react";

import { AppShellSkeleton } from "@/components/app/app-shell";
import { newOrgPath, orgPath } from "@/config/routes";
import { getMe } from "@/lib/api/server";

async function PickOrg(): Promise<never> {
  const me = await getMe();
  const first = me.orgs[0];
  redirect(first ? orgPath(first.slug) : newOrgPath);
}

/** `/app`: where sign-in lands. Opens the user's first org, or org creation when they have none. */
export default function AppHomePage() {
  return (
    <Suspense fallback={<AppShellSkeleton />}>
      <PickOrg />
    </Suspense>
  );
}
