import type { FindingSuppression } from "@august/shared";
import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { Suspense } from "react";

import { PageSkeleton } from "@/components/app/page-skeleton";
import { FindingBadges, FindingBody } from "@/components/findings/finding-body";
import { FindingHistory } from "@/components/findings/finding-history";
import { TriageActions } from "@/components/findings/triage-actions";
import { ArtifactImage } from "@/components/runs/artifact-image";
import { ArtifactLink } from "@/components/runs/artifact-link";
import { FlowEvidence } from "@/components/runs/flow-evidence";
import { ButtonLink } from "@/components/ui/button-link";
import { CopyButton } from "@/components/ui/copy-button";
import { PageHeader, Panel } from "@/components/ui/page-header";
import { orgPath } from "@/config/routes";
import { getOrg, orNotFound, serverApi } from "@/lib/api/server";
import { formatDateTime } from "@/lib/format";
import { can } from "@/lib/rbac";
import { phaseLabels, runRef, serverNow } from "@/lib/runs";
import { isId } from "@/lib/search-params";

/** Page title. */
export const metadata: Metadata = { title: "Finding" };

type Props = PageProps<"/[org]/findings/[finding]">;

const hidden: Record<FindingSuppression["scope"], string> = {
  fingerprint: "Hidden in every run of this repository",
  flow: "Everything found in this flow is hidden",
  path: "Everything found in matching files is hidden",
};

async function FindingPage({ params }: Pick<Props, "params">) {
  const { org: slug, finding: findingId } = await params;
  const { org } = await getOrg(slug);
  if (!isId(findingId)) {
    notFound();
  }
  const api = await serverApi(orgPath(org.slug, "findings", findingId));
  const { found, evidence, history, suppression } = await orNotFound(
    api.get("/v1/orgs/{org}/findings/{finding_id}", {
      path: { org: org.slug, finding_id: findingId },
    }),
  );
  const { finding } = found;
  const runHref = orgPath(org.slug, "runs", finding.run_id);
  const flowId = finding.location?.flow_id;
  // The flow's own page has the video, trace and logs of what went wrong.
  const flowRun =
    flowId === undefined
      ? undefined
      : (
          await api.get("/v1/orgs/{org}/runs/{run_id}", {
            path: { org: org.slug, run_id: finding.run_id },
          })
        ).flow_runs.find((f) => f.flow_id === flowId);
  // A failed flow shows its last steps; other findings show the evidence they came with.
  const failure =
    flowRun?.status === "failed"
      ? await api.get("/v1/orgs/{org}/runs/{run_id}/flow-runs/{flow_run_id}", {
          path: { org: org.slug, run_id: finding.run_id, flow_run_id: flowRun.id },
        })
      : undefined;
  const shots = evidence.filter((a) => a.kind === "screenshot");
  const files = evidence.filter((a) => a.kind !== "screenshot");
  return (
    <>
      <PageHeader
        title={finding.title}
        back={{ href: orgPath(org.slug, "findings"), label: "Findings" }}
        description={
          <span className="flex flex-wrap items-center gap-2">
            <FindingBadges finding={finding} />
            {phaseLabels[finding.phase]} · {found.repo_full_name} · {runRef(found)}
          </span>
        }
        actions={
          <ButtonLink href={runHref} variant="secondary" size="sm">
            Open run
          </ButtonLink>
        }
      />
      {can(org, "triage") ? <TriageActions findings={[found]} status={finding.status} /> : null}
      {suppression ? (
        <p className="text-sm text-muted-foreground">
          {hidden[suppression.scope]} since {formatDateTime(suppression.created_at)}:{" "}
          <span className="wrap-anywhere text-foreground">{suppression.reason}</span>
        </p>
      ) : null}
      {failure ? (
        <FlowEvidence org={org.slug} runHref={runHref} flow={failure.flow} steps={failure.steps} />
      ) : null}
      <Panel
        title="Details"
        actions={
          finding.suggested_fix ? (
            <CopyButton text={finding.suggested_fix} label="Copy fix" />
          ) : undefined
        }
      >
        <FindingBody finding={finding} />
      </Panel>
      {!failure && (evidence.length > 0 || flowRun) ? (
        <Panel
          title="Evidence"
          actions={
            flowRun ? (
              <ButtonLink href={`${runHref}/flows/${flowRun.id}`} variant="secondary" size="sm">
                See what happened
              </ButtonLink>
            ) : undefined
          }
        >
          {shots.map((shot) => (
            <ArtifactImage
              key={shot.id}
              org={org.slug}
              id={shot.id}
              alt="The page when it went wrong"
              className="w-full max-w-3xl rounded-lg border border-border bg-muted"
            />
          ))}
          {files.length > 0 ? (
            <div className="flex flex-wrap gap-3">
              {files.map((file) => (
                <ArtifactLink key={file.id} org={org.slug} id={file.id}>
                  Download {file.name}
                </ArtifactLink>
              ))}
            </div>
          ) : null}
        </Panel>
      ) : null}
      <Panel title="History" description="The latest runs of this repository with this finding.">
        <FindingHistory org={org.slug} history={history} now={serverNow()} />
      </Panel>
    </>
  );
}

/** `/[org]/findings/[finding]`: one finding with its evidence, its history across runs, and triage. */
export default function FindingDetailPage({ params }: Props) {
  return (
    <Suspense fallback={<PageSkeleton />}>
      <FindingPage params={params} />
    </Suspense>
  );
}
