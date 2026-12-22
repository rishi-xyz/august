import type { Org, Repo, RepoSetup } from "@august/shared";
import { notFound } from "next/navigation";
import type { ReactNode } from "react";

import { ButtonLink } from "@/components/ui/button-link";
import { PageHeader } from "@/components/ui/page-header";
import { EmptyState } from "@/components/ui/states";
import { orgPath } from "@/config/routes";
import { ApiError, type ApiClient } from "@/lib/api/client";
import { getOrg, serverApi } from "@/lib/api/server";
import { can } from "@/lib/rbac";

/** What a page about one repository starts from. */
export interface RepoContext {
  api: ApiClient;
  org: Org;
  repo: Repo;
}

/** Props of {@link ManagedRepoPage}. */
export interface ManagedRepoPageProps {
  params: Promise<{ org: string; repo: string }>;
  /** The page's path below the repository, e.g. "setup". */
  segment: string;
  /** The `h1`, before the repository's name. */
  title: string;
  description: string;
  /** Loads and renders the page for those who manage repositories. */
  render: (context: RepoContext) => Promise<ReactNode>;
}

/**
 * A page of one repository (`/[org]/repos/[repo]/…`) for those who manage
 * repositories: its header, and not-found or a refusal where they apply.
 */
export async function ManagedRepoPage({
  params,
  segment,
  title,
  description,
  render,
}: ManagedRepoPageProps) {
  const { org: slug, repo: repoId } = await params;
  const { org } = await getOrg(slug);
  const api = await serverApi(orgPath(org.slug, "repos", repoId, segment));
  const repos = await api.get("/v1/orgs/{org}/repos", { path: { org: org.slug } });
  const repo = repos.find((r) => r.id === repoId);
  if (!repo) {
    notFound();
  }
  return (
    <>
      <PageHeader
        title={`${title} ${repo.full_name}`}
        description={description}
        actions={
          <ButtonLink href={orgPath(org.slug, "repos")} variant="ghost" size="sm">
            All repos
          </ButtonLink>
        }
      />
      {can(org, "manage_repos") ? (
        await render({ api, org, repo })
      ) : (
        <EmptyState
          title="You can't manage repositories"
          description="Ask an owner or admin of this org to do it."
        />
      )}
    </>
  );
}

/** The repository's latest proposed august.yml, or null before the first one. */
export async function readRepoSetup({ api, org, repo }: RepoContext): Promise<RepoSetup | null> {
  try {
    return await api.get("/v1/orgs/{org}/repos/{repo_id}/setup", {
      path: { org: org.slug, repo_id: repo.id },
    });
  } catch (error) {
    if (error instanceof ApiError && error.status === 404) {
      return null;
    }
    throw error;
  }
}
