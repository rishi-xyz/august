import type { ReactNode } from "react";

import { Badge } from "@/components/ui/badge";
import { CheckIcon } from "@/components/ui/icons";

/** One step of the first-run checklist. */
export interface OnboardingStep {
  title: string;
  description: string;
  done: boolean;
  /** What to do next; shown only on the first unfinished step. */
  action: ReactNode;
}

/** The first-run checklist: finished steps are ticked, and the first open one carries its action. */
export function OnboardingSteps({ steps }: { steps: OnboardingStep[] }) {
  const current = steps.findIndex((step) => !step.done);
  return (
    <ol className="grid gap-3">
      {steps.map((step, i) => (
        <li
          key={step.title}
          aria-current={i === current ? "step" : undefined}
          className={`grid gap-3 rounded-lg border bg-background p-4 sm:p-6 ${
            i === current ? "border-primary" : "border-border"
          }`}
        >
          <div className="flex items-start justify-between gap-3">
            <div className="grid gap-1">
              <h2 className="text-base font-semibold">
                {i + 1}. {step.title}
              </h2>
              <p className="text-sm text-muted-foreground">{step.description}</p>
            </div>
            {step.done ? (
              <Badge tone="passed" icon={<CheckIcon className="size-3" />}>
                Done
              </Badge>
            ) : null}
          </div>
          {i === current ? <div>{step.action}</div> : null}
        </li>
      ))}
    </ol>
  );
}
