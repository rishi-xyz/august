import type { RunFlow, StepResult } from "@august/shared";

import { NoChecksNote } from "@/components/flows/no-checks-note";
import { ButtonLink } from "@/components/ui/button-link";
import { Panel } from "@/components/ui/page-header";
import { flowHref } from "@/lib/flows";

import { FilmStrip } from "./film-strip";
import { StepError } from "./step-error";

/** Props of {@link FlowEvidence}. */
export interface FlowEvidenceProps {
  /** The org's slug, for links. */
  org: string;
  /** The run's page; the flow's viewer is below it. */
  runHref: string;
  flow: RunFlow;
  steps: StepResult[];
}

/** One flow of a run with its screenshots: what broke, or what August just learned to do and wants reviewed. */
export function FlowEvidence({ org, runHref, flow, steps }: FlowEvidenceProps) {
  const at = steps.findIndex((step) => step.status === "failed");
  const step = steps[at];
  const viewer = `${runHref}/flows/${flow.id}`;
  const found = flow.mode === "explore";
  return (
    <Panel
      title={flow.flow_name}
      description={
        found
          ? "A new flow August found by exploring. Approve it, and every later run checks it."
          : `Replayed from version ${String(flow.flow_version)}.`
      }
      actions={
        <div className="flex flex-wrap gap-2">
          {found ? (
            <ButtonLink href={flowHref(org, flow.flow_id, flow.flow_version)} size="sm">
              Review the flow
            </ButtonLink>
          ) : null}
          <ButtonLink href={viewer} variant="secondary" size="sm">
            {found ? "See every step" : "See what happened"}
          </ButtonLink>
        </div>
      }
    >
      {step?.error ? (
        <StepError step={{ ...step, error: step.error }} at={at + 1} of={steps.length} />
      ) : null}
      {found ? <NoChecksNote steps={steps} /> : null}
      {steps.length > 0 ? <FilmStrip org={org} flowHref={viewer} steps={steps} /> : null}
    </Panel>
  );
}
