import type { FindingKind, FindingStatus } from "@august/shared";
import type { Metadata } from "next";
import { Suspense } from "react";

import { PageSkeleton } from "@/components/app/page-skeleton";
import { repoField, UrlFilter } from "@/components/app/url-filter";
import { FindingsList } from "@/components/findings/findings-list";
import { ButtonLink } from "@/components/ui/button-link";
import { FindingsIcon } from "@/components/ui/icons";
import { PageHeader } from "@/components/ui/page-header";
import { EmptyState } from "@/components/ui/states";
import { orgPath } from "@/config/routes";
import { readListPage, type ListPageProps } from "@/lib/api/list-page";
import { findingStatusLabels, kindLabels } from "@/lib/findings";
import { firstParam } from "@/lib/search-params";

/** Page title. */
export const metadata: Metadata = { title: "Findings" };

const statuses: FindingStatus[] = ["open", "acknowledged", "not_a_bug"];

async function Findings(props: ListPageProps) {
  const { org, query, path, api, repos, repo } = await readListPage(props, "findings");

  // Anything the URL holds that isn't a known value is ignored.
  const status = statuses.find((s) => s === firstParam(query.status)) ?? "open";
  const wanted = firstParam(query.kind) ?? "";
  const kind = Object.hasOwn(kindLabels, wanted) ? (wanted as FindingKind) : undefined;

  const { findings, total } = await api.get("/v1/orgs/{org}/findings", {
    path: { org: org.slug },
    query: { status, ...(repo ? { repo_id: repo } : {}), ...(kind ? { kind } : {}) },
  });
  const filtered = repo !== undefined || kind !== undefined || status !== "open";
  return (
    <>
      <PageHeader
        title="Findings"
        description="What the latest run of each branch and pull request found, each problem once."
      />
      <UrlFilter
        action={path}
        fields={[
          {
            name: "status",
            label: "Status",
            value: status,
            options: statuses.map((value) => ({ value, label: findingStatusLabels[value] })),
          },
          repoField(repos, repo),
          {
            name: "kind",
            label: "Kind",
            value: kind ?? "",
            options: [
              { value: "", label: "Any kind" },
              ...Object.entries(kindLabels).map(([value, label]) => ({ value, label })),
            ],
          },
        ]}
      />
      {findings.length > 0 ? (
        <>
          <FindingsList key={status} findings={findings} status={status} />
          {total > findings.length ? (
            <p className="text-sm text-muted-foreground">
              These are the {findings.length} most severe of {total}. Filter to see the others.
            </p>
          ) : null}
        </>
      ) : (
        <EmptyState
          icon={<FindingsIcon className="size-6" />}
          title={filtered ? "No findings match" : "Nothing open"}
          description={
            filtered
              ? "Try another status, repository or kind."
              : "The latest runs have no open findings. New ones show up here when a run finishes."
          }
          action={
            <ButtonLink
              href={filtered ? path : orgPath(org.slug, "runs")}
              variant="secondary"
              size="sm"
            >
              {filtered ? "Show open findings" : "See runs"}
            </ButtonLink>
          }
        />
      )}
    </>
  );
}

/** `/[org]/findings`: the inbox, by kind, with filters in the URL and bulk triage. */
export default function FindingsPage(props: PageProps<"/[org]/findings">) {
  return (
    <Suspense fallback={<PageSkeleton />}>
      <Findings {...props} />
    </Suspense>
  );
}
