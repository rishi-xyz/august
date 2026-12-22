"use client";

import type { Finding, RunDetail } from "@august/shared";

import { ActionAlert } from "@/components/app/action-alert";
import { useAction, useApi, useOrg } from "@/components/app/session";
import { FindingBody } from "@/components/findings/finding-body";
import { LiveRun } from "@/components/runs/live-run";
import { StopRunButton } from "@/components/runs/stop-run-button";
import { StatusPill } from "@/components/status-pill";
import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { ButtonLink } from "@/components/ui/button-link";
import { CheckIcon, ClockIcon, RunningIcon } from "@/components/ui/icons";
import { Panel } from "@/components/ui/page-header";
import { orgPath } from "@/config/routes";
import { can } from "@/lib/rbac";
import { bootStepIndex, bootSteps, canStop, isLive } from "@/lib/runs";

/** Props of {@link DryRun}. */
export interface DryRunProps {
  repoId: string;
  /** The proposal on the page: the one a dry run boots. */
  setupId: string;
  /** Its latest dry run with its findings, or null before the first. */
  last: { detail: RunDetail; findings: Finding[] } | null;
}

/** The wizard's dry run step: boot the proposed file on request, follow it live, and say how it went. */
export function DryRun({ repoId, setupId, last }: DryRunProps) {
  const org = useOrg();
  const run = last?.detail.run;
  const live = run !== undefined && isLive(run);
  return (
    <Panel
      title="Try it"
      description="A dry run boots the app with this file in a throwaway sandbox, before the repository has it. It runs the commands above with the stored secrets, so read them first. It tests nothing and doesn't show on GitHub."
      actions={
        run ? (
          <ButtonLink href={orgPath(org.slug, "runs", run.id)} variant="ghost" size="sm">
            Open the run
          </ButtonLink>
        ) : undefined
      }
    >
      {last ? <Progress {...last} /> : null}
      {live ? (
        canStop(run) && can(org, "operate_runs") ? (
          <div className="justify-self-start">
            <StopRunButton runId={run.id} />
          </div>
        ) : null
      ) : (
        <StartDryRunButton
          repoId={repoId}
          setupId={setupId}
          label={run ? "Try again" : "Start a dry run"}
        />
      )}
    </Panel>
  );
}

function Progress({ detail: { run, phases }, findings }: NonNullable<DryRunProps["last"]>) {
  if (isLive(run)) {
    const current = bootStepIndex(phases.find((p) => p.phase === "boot"));
    return (
      <>
        <LiveRun runId={run.id} />
        <div role="status" className="flex items-center gap-2 text-sm">
          <StatusPill status={run.status} />
          {bootSteps[current]?.label ?? "Getting a sandbox ready"}
        </div>
        <ol className="grid gap-2 text-sm">
          {bootSteps.map(({ id, label }, i) => {
            const booted = run.status !== "queued" && run.status !== "booting";
            const Icon =
              booted || i < current ? CheckIcon : i === current ? RunningIcon : ClockIcon;
            return (
              <li
                key={id}
                aria-current={!booted && i === current ? "step" : undefined}
                className={`flex items-center gap-2 ${booted || i <= current ? "" : "text-muted-foreground"}`}
              >
                <Icon className="size-4 shrink-0" />
                {label}
              </li>
            );
          })}
        </ol>
      </>
    );
  }
  switch (run.status) {
    case "passed":
      return (
        <Alert tone="success" title="The app boots with this file">
          It built, started and answered its health check.
        </Alert>
      );
    case "canceled":
      return <Alert title="The dry run was stopped" />;
    case "timed_out":
      return <Alert tone="error" title="The dry run took too long and was stopped" />;
    default:
      return findings.length > 0 ? (
        findings.map((finding) => (
          <Alert key={finding.id} tone="error" title={finding.title}>
            <FindingBody finding={finding} />
          </Alert>
        ))
      ) : (
        <Alert tone="error" title="The dry run failed">
          Open the run to see what happened.
        </Alert>
      );
  }
}

/** Boots the proposal the person is looking at (`POST …/setup/dry-run`); the API refuses any other. */
function StartDryRunButton({
  repoId,
  setupId,
  label,
}: Pick<DryRunProps, "repoId" | "setupId"> & { label: string }) {
  const api = useApi();
  const org = useOrg();
  const { pending, error, run } = useAction();
  return (
    <div className="grid justify-items-start gap-3">
      <Button
        size="sm"
        variant="secondary"
        pending={pending}
        onClick={() => {
          run(() =>
            api.post("/v1/orgs/{org}/repos/{repo_id}/setup/dry-run", {
              path: { org: org.slug, repo_id: repoId },
              body: { setup_id: setupId },
            }),
          );
        }}
      >
        {label}
      </Button>
      <ActionAlert error={error} />
    </div>
  );
}
