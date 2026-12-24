import type { Metadata } from "next";
import { Suspense } from "react";

import { PageSkeleton } from "@/components/app/page-skeleton";
import { repoField, UrlFilter } from "@/components/app/url-filter";
import { FlowsTable } from "@/components/flows/flows-table";
import { ButtonLink } from "@/components/ui/button-link";
import { FlowsIcon } from "@/components/ui/icons";
import { PageHeader } from "@/components/ui/page-header";
import { EmptyState } from "@/components/ui/states";
import { orgPath } from "@/config/routes";
import { serverNow } from "@/lib/runs";
import { readListPage, type ListPageProps } from "@/lib/api/list-page";

/** Page title. */
export const metadata: Metadata = { title: "Flows" };

async function Flows(props: ListPageProps) {
  const { org, path, api, repos, repo } = await readListPage(props, "flows");
  const flows = await api.get("/v1/orgs/{org}/flows", {
    path: { org: org.slug },
    query: repo ? { repo_id: repo } : {},
  });
  return (
    <>
      <PageHeader
        title="Flows"
        description="Paths through your apps that August found by exploring. An approved flow is a test: runs replay it without a model."
      />
      {flows.length > 0 || repo ? (
        <UrlFilter action={path} fields={[repoField(repos, repo)]} />
      ) : null}
      {flows.length > 0 ? (
        <FlowsTable org={org.slug} flows={flows} repos={repos} now={serverNow()} />
      ) : (
        <EmptyState
          icon={<FlowsIcon className="size-6" />}
          title={repo ? "No flows in this repository" : "No flows yet"}
          description="Runs explore the app and save what they find here as drafts, for you to approve."
          action={
            <ButtonLink
              href={repo ? path : orgPath(org.slug, "runs")}
              variant="secondary"
              size="sm"
            >
              {repo ? "Show all flows" : "Go to runs"}
            </ButtonLink>
          }
        />
      )}
    </>
  );
}

/** `/[org]/flows`: the flow library, with a repository filter in the URL. */
export default function FlowsPage(props: PageProps<"/[org]/flows">) {
  return (
    <Suspense fallback={<PageSkeleton />}>
      <Flows {...props} />
    </Suspense>
  );
}
