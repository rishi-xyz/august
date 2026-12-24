import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { Suspense } from "react";

import { PageSkeleton } from "@/components/app/page-skeleton";
import { FlowEvidence } from "@/components/runs/flow-evidence";
import { LiveRun } from "@/components/runs/live-run";
import { PhaseWaterfall } from "@/components/runs/phase-waterfall";
import { RunFacts } from "@/components/runs/run-facts";
import { RunFindings } from "@/components/runs/run-findings";
import { RunFlows } from "@/components/runs/run-flows";
import { RunControls, RunRoutes } from "@/components/runs/run-tried";
import { StopRunButton } from "@/components/runs/stop-run-button";
import { runStatusLook } from "@/components/status-pill";
import { toneClassName } from "@/components/ui/badge";
import { PageHeader, Panel } from "@/components/ui/page-header";
import { orgPath } from "@/config/routes";
import { getOrg, orNotFound, readRun, serverApi } from "@/lib/api/server";
import { isUnresolved } from "@/lib/findings";
import { can } from "@/lib/rbac";
import { canStop, flowsToShow, isLive, runRef, runVerdict, serverNow } from "@/lib/runs";
import { isId } from "@/lib/search-params";
import { triedControls, triedRoutes } from "@/lib/tried";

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
  const { detail, findings: all } = await orNotFound(readRun(api, org.slug, runId));
  const now = serverNow();
  const { run, phases, flow_runs: flows } = detail;
  const findings = all.filter(isUnresolved);
  const live = isLive(run);
  const runHref = orgPath(org.slug, "runs", run.id);
  const shown = await Promise.all(
    flowsToShow(flows).map(({ id }) =>
      api.get("/v1/orgs/{org}/runs/{run_id}/flow-runs/{flow_run_id}", {
        path: { org: org.slug, run_id: run.id, flow_run_id: id },
      }),
    ),
  );
  const { tone, Icon } = runStatusLook[run.status];
  return (
    <>
      {live ? <LiveRun runId={run.id} /> : null}
      <PageHeader
        back={{ href: orgPath(org.slug, "runs"), label: "Runs" }}
        icon={<Icon className={`size-6 ${toneClassName[tone].icon}`} />}
        title={runVerdict(detail, findings)}
        description={`${run.repo_full_name}, ${runRef(run)}`}
        actions={
          canStop(run) && can(org, "operate_runs") ? <StopRunButton runId={run.id} /> : undefined
        }
      />
      <RunFacts detail={detail} now={now} />
      {shown.map(({ flow, steps }) => (
        <FlowEvidence key={flow.id} org={org.slug} runHref={runHref} flow={flow} steps={steps} />
      ))}
      {findings.length > 0 ? (
        <Panel
          title="Findings"
          description={`${String(run.new_findings)} new, ${String(run.findings - run.new_findings)} already on the default branch.`}
        >
          <RunFindings org={org.slug} findings={findings} />
        </Panel>
      ) : null}
      <Panel
        title="Timeline"
        description={
          findings.length > 0
            ? undefined
            : live
              ? "Findings arrive when these are done."
              : "This run reported no findings."
        }
      >
        {phases.length > 0 ? (
          <PhaseWaterfall run={run} phases={phases} now={now} />
        ) : (
          <p className="text-sm text-muted-foreground">
            {live
              ? "Nothing yet. Each part of the run shows up here as soon as it starts."
              : "The run ended before anything started."}
          </p>
        )}
      </Panel>
      {flows.length > 0 ? (
        <Panel title="All flows in this run">
          <RunFlows runHref={runHref} flows={flows} />
        </Panel>
      ) : null}
      <RunControls controls={triedControls(phases)} />
      <RunRoutes routes={triedRoutes(phases)} />
    </>
  );
}

/** `/[org]/runs/[run]`: one run, updating live: how it went, the screenshots behind that, findings, timeline, flows, controls and backend routes. */
export default function RunDetailPage({ params }: Props) {
  return (
    <Suspense fallback={<PageSkeleton />}>
      <RunPage params={params} />
    </Suspense>
  );
}
