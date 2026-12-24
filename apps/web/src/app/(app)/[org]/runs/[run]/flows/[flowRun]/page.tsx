import type { ArtifactKind } from "@august/shared";
import type { Metadata } from "next";
import { cookies } from "next/headers";
import Link from "next/link";
import { notFound } from "next/navigation";
import { Suspense } from "react";

import { PageSkeleton } from "@/components/app/page-skeleton";
import { ArtifactLink } from "@/components/runs/artifact-link";
import { FlowLogs } from "@/components/runs/flow-logs";
import { FlowPlayer } from "@/components/runs/flow-player";
import { outcomeLook } from "@/components/runs/outcome-look";
import { flowModes } from "@/components/runs/run-flows";
import { Badge } from "@/components/ui/badge";
import { buttonClassName } from "@/components/ui/button";
import { ButtonLink } from "@/components/ui/button-link";
import { CopyButton } from "@/components/ui/copy-button";
import { PageHeader, Panel } from "@/components/ui/page-header";
import { Skeleton } from "@/components/ui/states";
import { sessionCookie } from "@/config/api";
import { orgPath } from "@/config/routes";
import { getOrg, orNotFound, serverApi } from "@/lib/api/server";
import { flowHref } from "@/lib/flows";
import { formatDuration } from "@/lib/format";
import { firstParam, isId } from "@/lib/search-params";

/** Page title. */
export const metadata: Metadata = { title: "Flow" };

const logs = [
  { show: "console", kind: "log", label: "Console" },
  { show: "network", kind: "har", label: "Network" },
] as const;

const traceCommand = "npx playwright show-trace trace.zip";

async function FlowViewer({
  params,
  searchParams,
}: PageProps<"/[org]/runs/[run]/flows/[flowRun]">) {
  const { org: slug, run: runId, flowRun: flowRunId } = await params;
  const { org } = await getOrg(slug);
  if (!isId(runId) || !isId(flowRunId)) {
    notFound();
  }
  const runHref = orgPath(org.slug, "runs", runId);
  const href = `${runHref}/flows/${flowRunId}`;
  const api = await serverApi(href);
  const { flow, steps, artifacts } = await orNotFound(
    api.get("/v1/orgs/{org}/runs/{run_id}/flow-runs/{flow_run_id}", {
      path: { org: org.slug, run_id: runId, flow_run_id: flowRunId },
    }),
  );
  const show = firstParam((await searchParams).show);
  const recorded = (kind: ArtifactKind) => artifacts.find((a) => a.kind === kind);
  const available = logs.filter(({ kind }) => recorded(kind));
  const open = available.find((log) => log.show === show);
  const log = open && recorded(open.kind);
  const trace = recorded("trace");
  const session = (await cookies()).get(sessionCookie)?.value ?? "";
  const { label, tone, Icon } = outcomeLook[flow.status];
  return (
    <>
      <PageHeader
        title={flow.flow_name}
        description={
          <span className="flex flex-wrap items-center gap-2">
            <Badge tone={tone} icon={<Icon className="size-3.5" />}>
              {label}
            </Badge>
            {flowModes[flow.mode]} {flow.mode === "explore" ? "as" : "from"} version{" "}
            {flow.flow_version}
            {flow.duration_ms === undefined ? "" : ` in ${formatDuration(flow.duration_ms)}`}
          </span>
        }
        actions={
          <div className="flex flex-wrap gap-2">
            <ButtonLink
              href={flowHref(org.slug, flow.flow_id, flow.flow_version)}
              variant="secondary"
              size="sm"
            >
              Review this version
            </ButtonLink>
            <ButtonLink href={runHref} variant="ghost" size="sm">
              Back to the run
            </ButtonLink>
          </div>
        }
      />
      <Panel title="Steps">
        <FlowPlayer org={org.slug} steps={steps} video={recorded("video")?.id} />
      </Panel>
      {available.length > 0 ? (
        <Panel
          title="Logs"
          actions={
            log ? (
              <ArtifactLink org={org.slug} id={log.id}>
                Download
              </ArtifactLink>
            ) : undefined
          }
        >
          <nav aria-label="Logs" className="flex gap-2">
            {available.map((item) => (
              <Link
                key={item.show}
                href={`${href}?show=${item.show}`}
                scroll={false}
                aria-current={item === open ? "page" : undefined}
                className={buttonClassName(item === open ? "secondary" : "ghost", "sm")}
              >
                {item.label}
              </Link>
            ))}
          </nav>
          {log ? (
            <Suspense key={log.id} fallback={<Skeleton className="h-32 w-full" />}>
              <FlowLogs org={org.slug} artifact={log} session={session} />
            </Suspense>
          ) : null}
        </Panel>
      ) : null}
      {trace ? (
        <Panel
          title="Playwright trace"
          description="Every action with the page before and after it. Download it, then open it on your machine with Playwright's trace viewer:"
        >
          <pre className="overflow-x-auto rounded-md bg-muted p-3 font-mono text-xs">
            {traceCommand}
          </pre>
          <div className="flex flex-wrap gap-3">
            <ArtifactLink org={org.slug} id={trace.id}>
              Download trace
            </ArtifactLink>
            <CopyButton text={traceCommand} label="Copy command" />
          </div>
        </Panel>
      ) : null}
    </>
  );
}

/** `/[org]/runs/[run]/flows/[flowRun]`: one flow step by step, with screenshots, video, logs and trace. */
export default function FlowViewerPage(props: PageProps<"/[org]/runs/[run]/flows/[flowRun]">) {
  return (
    <Suspense fallback={<PageSkeleton />}>
      <FlowViewer {...props} />
    </Suspense>
  );
}
