import type { Metadata } from "next";
import { Suspense } from "react";

import { PageSkeleton } from "@/components/app/page-skeleton";
import { ConnectGitHub } from "@/components/repos/connect-github";
import { ReposTable } from "@/components/repos/repos-table";
import { ButtonLink } from "@/components/ui/button-link";
import { ReposIcon } from "@/components/ui/icons";
import { PageHeader } from "@/components/ui/page-header";
import { EmptyState } from "@/components/ui/states";
import { orgPath } from "@/config/routes";
import { getFeatures, getOrg, serverApi } from "@/lib/api/server";

/** Page title. */
export const metadata: Metadata = { title: "Repos" };

async function Repos({ params }: Pick<PageProps<"/[org]/repos">, "params">) {
  const { org } = await getOrg((await params).org);
  const api = await serverApi(orgPath(org.slug, "repos"));
  const [repos, features] = await Promise.all([
    api.get("/v1/orgs/{org}/repos", { path: { org: org.slug } }),
    getFeatures(),
  ]);
  return (
    <>
      <PageHeader
        title="Repos"
        description="The repositories August can test. With runs on, pull requests and pushes to the default branch start one."
        actions={
          repos.length > 0 ? (
            <ButtonLink
              href={orgPath(org.slug, "settings", "github")}
              variant="secondary"
              size="sm"
            >
              Manage GitHub
            </ButtonLink>
          ) : null
        }
      />
      {repos.length > 0 ? (
        <ReposTable repos={repos} />
      ) : (
        <EmptyState
          icon={<ReposIcon className="size-6" />}
          title="No repositories yet"
          description="Connect a GitHub account and pick the repositories August may read."
          action={<ConnectGitHub org={org} features={features} />}
        />
      )}
    </>
  );
}

/** `/[org]/repos`: the org's connected repositories; admins turn runs on or off. */
export default function ReposPage({ params }: PageProps<"/[org]/repos">) {
  return (
    <Suspense fallback={<PageSkeleton />}>
      <Repos params={params} />
    </Suspense>
  );
}
