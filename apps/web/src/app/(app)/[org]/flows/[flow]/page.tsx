import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { Suspense } from "react";

import { PageSkeleton } from "@/components/app/page-skeleton";
import { FlowVersions } from "@/components/flows/flow-versions";
import { VersionDetail } from "@/components/flows/version-detail";
import { ButtonLink } from "@/components/ui/button-link";
import { PageHeader, Panel } from "@/components/ui/page-header";
import { orgPath } from "@/config/routes";
import { getOrg, orNotFound, serverApi } from "@/lib/api/server";
import { defaultVersion, flowHref } from "@/lib/flows";
import { can } from "@/lib/rbac";
import { firstParam, isId } from "@/lib/search-params";

/** Page title. */
export const metadata: Metadata = { title: "Flow" };

async function FlowPage({ params, searchParams }: PageProps<"/[org]/flows/[flow]">) {
  const { org: slug, flow: flowId } = await params;
  const { org } = await getOrg(slug);
  if (!isId(flowId)) {
    notFound();
  }
  const api = await serverApi(flowHref(org.slug, flowId));
  const [flows, versions] = await orNotFound(
    Promise.all([
      api.get("/v1/orgs/{org}/flows", { path: { org: org.slug } }),
      api.get("/v1/orgs/{org}/flows/{flow_id}/versions", {
        path: { org: org.slug, flow_id: flowId },
      }),
    ]),
  );
  const flow = flows.find((f) => f.id === flowId);
  const wanted = firstParam((await searchParams).version);
  // A version the flow doesn't have is ignored.
  const version = versions.find((v) => String(v.version) === wanted) ?? defaultVersion(versions);
  if (!flow || !version) {
    notFound();
  }
  return (
    <>
      <PageHeader
        title={flow.name}
        description={
          flow.approved_version === undefined
            ? "Not a test yet: runs replay a flow once one of its versions is approved."
            : `Runs replay version ${String(flow.approved_version)}${flow.smoke ? ", whatever a change touches" : ""}.`
        }
        actions={
          <ButtonLink href={orgPath(org.slug, "flows")} variant="ghost" size="sm">
            All flows
          </ButtonLink>
        }
      />
      <VersionDetail
        key={version.id}
        org={org.slug}
        version={version}
        versions={versions}
        mayApprove={can(org, "triage")}
      />
      <Panel title="Versions" description="A version never changes: healing or exploring adds one.">
        <FlowVersions org={org.slug} versions={versions} current={version} />
      </Panel>
    </>
  );
}

/** `/[org]/flows/[flow]`: a flow's versions, with one (`?version=`) to read, approve or export. */
export default function FlowLibraryEntryPage(props: PageProps<"/[org]/flows/[flow]">) {
  return (
    <Suspense fallback={<PageSkeleton />}>
      <FlowPage {...props} />
    </Suspense>
  );
}
