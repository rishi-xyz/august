import type { RunStatus } from "@august/shared";
import type { Metadata } from "next";
import { Suspense } from "react";

import { AutoRefresh } from "@/components/app/auto-refresh";
import { PageSkeleton } from "@/components/app/page-skeleton";
import { repoField, UrlFilter } from "@/components/app/url-filter";
import { RunsTable } from "@/components/runs/runs-table";
import { runStatusLook } from "@/components/status-pill";
import { ButtonLink } from "@/components/ui/button-link";
import { RunsIcon } from "@/components/ui/icons";
import { PageHeader } from "@/components/ui/page-header";
import { EmptyState } from "@/components/ui/states";
import { onboardingSegment, orgPath } from "@/config/routes";
import { readListPage, type ListPageProps } from "@/lib/api/list-page";
import { isLive, serverNow } from "@/lib/runs";
import { firstParam, isId } from "@/lib/search-params";

/** Page title. */
export const metadata: Metadata = { title: "Runs" };

async function Runs(props: ListPageProps) {
  const { org, query, path, api, repos, repo } = await readListPage(props, "runs");

  // Anything the URL holds that isn't a known value is ignored.
  const wanted = firstParam(query.status) ?? "";
  const status = Object.hasOwn(runStatusLook, wanted) ? (wanted as RunStatus) : undefined;
  const cursor = firstParam(query.before) ?? "";
  const before = isId(cursor) ? cursor : undefined;

  const page = await api.get("/v1/orgs/{org}/runs", {
    path: { org: org.slug },
    query: {
      ...(repo ? { repo_id: repo } : {}),
      ...(status ? { status } : {}),
      ...(before ? { before } : {}),
    },
  });
  const link = (extra: Record<string, string>) => {
    const search = new URLSearchParams({
      ...(repo ? { repo } : {}),
      ...(status ? { status } : {}),
      ...extra,
    }).toString();
    return search ? `${path}?${search}` : path;
  };
  const filtered = repo !== undefined || status !== undefined || before !== undefined;
  return (
    <>
      <PageHeader
        title="Runs"
        description="Every pull request, push and manual run August has tested, newest first."
      />
      {page.runs.length > 0 || filtered ? (
        <UrlFilter
          action={path}
          fields={[
            repoField(repos, repo),
            {
              name: "status",
              label: "Status",
              value: status ?? "",
              options: [
                { value: "", label: "Any status" },
                ...Object.entries(runStatusLook).map(([value, { label }]) => ({ value, label })),
              ],
            },
          ]}
        />
      ) : null}
      {page.runs.length > 0 ? (
        <>
          {page.runs.some(isLive) ? <AutoRefresh everyMs={5000} /> : null}
          <RunsTable org={org.slug} runs={page.runs} now={serverNow()} />
        </>
      ) : (
        <EmptyState
          icon={<RunsIcon className="size-6" />}
          title={filtered ? "No runs match" : "No runs yet"}
          description={
            filtered
              ? "Try another repository or status."
              : "Connect a repository, then open or update a pull request to start the first one."
          }
          action={
            <ButtonLink
              href={filtered ? path : orgPath(org.slug, onboardingSegment)}
              variant="secondary"
              size="sm"
            >
              {filtered ? "Show all runs" : "Get started"}
            </ButtonLink>
          }
        />
      )}
      {before !== undefined || page.next_before !== undefined ? (
        <nav aria-label="Pages of runs" className="flex gap-3">
          {before === undefined ? null : (
            <ButtonLink href={link({})} variant="secondary" size="sm">
              Newest
            </ButtonLink>
          )}
          {page.next_before === undefined ? null : (
            <ButtonLink href={link({ before: page.next_before })} variant="secondary" size="sm">
              Older
            </ButtonLink>
          )}
        </nav>
      ) : null}
    </>
  );
}

/** `/[org]/runs`: the org's runs with filters in the URL; the list refreshes while one is going. */
export default function RunsPage(props: PageProps<"/[org]/runs">) {
  return (
    <Suspense fallback={<PageSkeleton />}>
      <Runs {...props} />
    </Suspense>
  );
}
