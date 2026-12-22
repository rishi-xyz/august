import type { RunDetail } from "@august/shared";
import type { ReactNode } from "react";

import { StatusPill } from "@/components/status-pill";
import { focusRing } from "@/components/ui/styles";
import { formatCost, formatDateTime } from "@/lib/format";

import { RunElapsed } from "./run-elapsed";

function Fact({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="grid content-start gap-0.5">
      <dt className="text-xs text-muted-foreground">{label}</dt>
      <dd className="text-sm">{children}</dd>
    </div>
  );
}

function GitHubLink({ href, children }: { href: string; children: ReactNode }) {
  return (
    <a
      href={href}
      target="_blank"
      rel="noreferrer"
      className={`rounded-sm underline underline-offset-2 ${focusRing}`}
    >
      {children}
    </a>
  );
}

/** The facts about a run at a glance: status, what it tested, where, how long and at what cost. */
export function RunFacts({
  detail: { run, repo_url },
  now,
}: {
  detail: Pick<RunDetail, "run" | "repo_url">;
  now: number;
}) {
  return (
    <dl className="flex flex-wrap gap-x-8 gap-y-4">
      <Fact label="Status">
        <StatusPill status={run.status} />
      </Fact>
      {run.pr_number === undefined ? null : (
        <Fact label="Pull request">
          <GitHubLink href={`${repo_url}/pull/${String(run.pr_number)}`}>
            #{run.pr_number}
          </GitHubLink>
          {run.from_fork ? " from a fork" : ""}
        </Fact>
      )}
      <Fact label="Branch">
        <span className="font-mono text-xs wrap-anywhere">{run.branch}</span>
      </Fact>
      <Fact label="Commit">
        <GitHubLink href={`${repo_url}/commit/${run.head_sha}`}>
          <span className="font-mono text-xs">{run.head_sha.slice(0, 7)}</span>
        </GitHubLink>
      </Fact>
      {run.dry_run ? <Fact label="Kind">Dry run (boots only)</Fact> : null}
      <Fact label="Runs on">{run.mode === "cloud" ? "August cloud" : "Your runner"}</Fact>
      <Fact label="Time">
        <RunElapsed run={run} now={now} />
      </Fact>
      <Fact label="Model cost">{formatCost(run.cost_usd)}</Fact>
      <Fact label="Created">{formatDateTime(run.created_at)}</Fact>
    </dl>
  );
}
