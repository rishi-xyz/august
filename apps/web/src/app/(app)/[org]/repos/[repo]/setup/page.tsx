import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { Suspense } from "react";

import { PageSkeleton } from "@/components/app/page-skeleton";
import { SetupProposal } from "@/components/setup/setup-proposal";
import { ButtonLink } from "@/components/ui/button-link";
import { PageHeader } from "@/components/ui/page-header";
import { EmptyState } from "@/components/ui/states";
import { orgPath } from "@/config/routes";
import { ApiError } from "@/lib/api/client";
import { getOrg, serverApi } from "@/lib/api/server";
import { can } from "@/lib/rbac";

/** Page title. */
export const metadata: Metadata = { title: "Set up a repository" };

type Props = Pick<PageProps<"/[org]/repos/[repo]/setup">, "params">;

async function RepoSetupWizard({ params }: Props) {
  const { org: slug, repo: repoId } = await params;
  const { org } = await getOrg(slug);
  const api = await serverApi(orgPath(org.slug, "repos", repoId, "setup"));
  const repos = await api.get("/v1/orgs/{org}/repos", { path: { org: org.slug } });
  const repo = repos.find((r) => r.id === repoId);
  if (!repo) {
    notFound();
  }
  const header = (
    <PageHeader
      title={`Set up ${repo.full_name}`}
      description="august.yml tells August how to build, start and test the app. It's optional: without one, a run uses what August detects."
      actions={
        <ButtonLink href={orgPath(org.slug, "repos")} variant="ghost" size="sm">
          All repos
        </ButtonLink>
      }
    />
  );
  if (!can(org, "manage_repos")) {
    return (
      <>
        {header}
        <EmptyState
          title="You can't set up repositories"
          description="Ask an owner or admin of this org to do it."
        />
      </>
    );
  }
  const setup = await api
    .get("/v1/orgs/{org}/repos/{repo_id}/setup", { path: { org: org.slug, repo_id: repo.id } })
    .catch((error: unknown) => {
      if (error instanceof ApiError && error.status === 404) {
        return null; // nothing proposed yet
      }
      throw error;
    });
  return (
    <>
      {header}
      <SetupProposal repoId={repo.id} setup={setup} />
    </>
  );
}

/** `/[org]/repos/[repo]/setup`: proposes an august.yml, which a person reviews and adds on GitHub. */
export default function RepoSetupPage({ params }: Props) {
  return (
    <Suspense fallback={<PageSkeleton />}>
      <RepoSetupWizard params={params} />
    </Suspense>
  );
}
