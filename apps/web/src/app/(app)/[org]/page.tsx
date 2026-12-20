import { redirect } from "next/navigation";

import { orgNav } from "@/config/nav";
import { orgPath } from "@/config/routes";

/** `/[org]` opens the first sidebar entry (Runs, dashboard.md). */
export default async function OrgIndexPage({ params }: PageProps<"/[org]">) {
  const { org } = await params;
  redirect(orgPath(org, orgNav[0]?.segment ?? ""));
}
