import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { Suspense } from "react";

import { PageSkeleton } from "@/components/app/page-skeleton";
import { LiveRun } from "@/components/runs/live-run";
import { PhaseWaterfall } from "@/components/runs/phase-waterfall";
import { RunFacts } from "@/components/runs/run-facts";
import { RunFindings } from "@/components/runs/run-findings";
import { RunFlows } from "@/components/runs/run-flows";
import { StopRunButton } from "@/components/runs/stop-run-button";
import { ButtonLink } from "@/components/ui/button-link";
import { PageHeader, Panel } from "@/components/ui/page-header";
import { orgPath } from "@/config/routes";
import { getOrg, orNotFound, serverApi } from "@/lib/api/server";
import { isUnresolved } from "@/lib/findings";
import { can } from "@/lib/rbac";
import { canStop, isLive, runRef, serverNow } from "@/lib/runs";
import { isId } from "@/lib/search-params";

/** Page title. */
export const metadata: Metadata = { title: "Run" };

type Props = Pick<PageProps<"/[org]/runs/[run]">, "params">;

async function RunPage({ params }: Props) {
  const { org: slug, run: runId } = await params;
  const { org } = await getOrg(slug);
  if (!isId(runId)) {
    notFound();
  }
  const api = await serverApi(orgPath(org.slug, "runs", runId));
  const path = { org: org.slug, run_id: runId };
  const [detail, all] = await orNotFound(
    Promise.all([
      api.get("/v1/orgs/{org}/runs/{run_id}", { path }),
      api.get("/v1/orgs/{org}/runs/{run_id}/findings", { path }),
    ]),
  );
  const now = serverNow();
  const { run, phases, flow_runs: flows } = detail;
  const findings = all.filter(isUnresolved);
  const live = isLive(run);
  return (
    <>
      {live ? <LiveRun runId={run.id} /> : null}
      <PageHeader
        title={`${run.repo_full_name} · ${runRef(run)}`}
        actions={
          <>
            <ButtonLink href={orgPath(org.slug, "runs")} variant="ghost" size="sm">
              All runs
            </ButtonLink>
            {canStop(run) && can(org, "operate_runs") ? <StopRunButton runId={run.id} /> : null}
          </>
        }
      />
      <RunFacts detail={detail} now={now} />
      <Panel title="Phases">
        {phases.length > 0 ? (
          <PhaseWaterfall run={run} phases={phases} now={now} />
        ) : (
          <p className="text-sm text-muted-foreground">
            {live
              ? "Nothing yet. Phases show up here as soon as the runner starts them."
              : "The run ended before any phase started."}
          </p>
        )}
      </Panel>
      <Panel
        title="Findings"
        description={
          findings.length > 0
            ? `${String(run.new_findings)} new, ${String(run.findings - run.new_findings)} already on the default branch.`
            : undefined
        }
      >
        {findings.length > 0 ? (
          <RunFindings org={org.slug} findings={findings} />
        ) : (
          <p className="text-sm text-muted-foreground">
            {live ? "Findings arrive when the phases are done." : "This run reported no findings."}
          </p>
        )}
      </Panel>
      {flows.length > 0 ? (
        <Panel title="Flows">
          <RunFlows runHref={orgPath(org.slug, "runs", run.id)} flows={flows} />
        </Panel>
      ) : null}
    </>
  );
}

/** `/[org]/runs/[run]`: one run, updating live: facts, phase waterfall, findings and flows. */
export default function RunDetailPage({ params }: Props) {
  return (
    <Suspense fallback={<PageSkeleton />}>
      <RunPage params={params} />
    </Suspense>
  );
}
