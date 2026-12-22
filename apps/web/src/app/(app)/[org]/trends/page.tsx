import type { MetricsRange } from "@august/shared";
import type { Metadata } from "next";
import { Suspense } from "react";

import { PageSkeleton } from "@/components/app/page-skeleton";
import { repoField, UrlFilter } from "@/components/app/url-filter";
import { Trends } from "@/components/trends/trends";
import { ButtonLink } from "@/components/ui/button-link";
import { TrendsIcon } from "@/components/ui/icons";
import { PageHeader } from "@/components/ui/page-header";
import { EmptyState } from "@/components/ui/states";
import { orgPath } from "@/config/routes";
import { readListPage, type ListPageProps } from "@/lib/api/list-page";
import { firstParam } from "@/lib/search-params";
import { rangeLabels } from "@/lib/trends";

/** Page title. */
export const metadata: Metadata = { title: "Trends" };

async function TrendsContent(props: ListPageProps) {
  const { org, query, path, api, repos, repo } = await readListPage(props, "trends");
  const wanted = firstParam(query.range) ?? "";
  const range = Object.hasOwn(rangeLabels, wanted) ? (wanted as MetricsRange) : "month";
  const metrics = await api.get("/v1/orgs/{org}/metrics", {
    path: { org: org.slug },
    query: { range, ...(repo ? { repo_id: repo } : {}) },
  });
  const { bucket_days: days, kept_days: kept, points, total } = metrics;
  return (
    <>
      <PageHeader title="Trends" description="How runs go over time, by the day they finished." />
      <UrlFilter
        action={path}
        fields={[
          {
            name: "range",
            label: "Range",
            value: range,
            options: Object.entries(rangeLabels).map(([value, label]) => ({ value, label })),
          },
          repoField(repos, repo),
        ]}
      />
      {days * points.length > kept ? (
        <p className="text-sm text-muted-foreground">
          Your plan keeps runs for {kept} days, so older days are empty or incomplete.
        </p>
      ) : null}
      {total.runs > 0 ? (
        <Trends metrics={metrics} />
      ) : (
        <EmptyState
          icon={<TrendsIcon className="size-6" />}
          title="No finished runs in this range"
          description="Trends show up here once a run finishes."
          action={
            <ButtonLink href={orgPath(org.slug, "runs")} variant="secondary" size="sm">
              See runs
            </ButtonLink>
          }
        />
      )}
    </>
  );
}

/** `/[org]/trends`: pass rate, flake rate, run time, cost and new problems over time, per repository. */
export default function TrendsPage(props: PageProps<"/[org]/trends">) {
  return (
    <Suspense fallback={<PageSkeleton />}>
      <TrendsContent {...props} />
    </Suspense>
  );
}
