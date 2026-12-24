import type { StepResult } from "@august/shared";

import { FailedIcon } from "@/components/ui/icons";
import { focusRing } from "@/components/ui/styles";
import { errorText, stepText } from "@/lib/steps";

/** Props of {@link StepError}. */
export interface StepErrorProps {
  /** The failed step. */
  step: StepResult & { error: string };
  /** Its place in the flow, from 1, and how many steps there are. */
  at: number;
  of: number;
}

/** Why a step failed: which one, in words, with the tool's own message kept for whoever needs it. */
export function StepError({ step, at, of }: StepErrorProps) {
  const plain = errorText(step.error);
  const raw = (
    <p className="font-mono text-xs leading-5 wrap-anywhere whitespace-pre-wrap">{step.error}</p>
  );
  return (
    <div role="note" className="flex gap-2 rounded-md bg-status-failed/10 p-3 text-sm">
      <FailedIcon className="mt-0.5 size-4 shrink-0 text-status-failed" />
      <div className="grid min-w-0 flex-1 gap-1">
        <p className="font-medium wrap-anywhere">
          Step {at} of {of}: {stepText(step)}
        </p>
        {plain ? (
          <>
            <p className="wrap-anywhere">{plain}</p>
            <details>
              <summary
                className={`w-fit cursor-pointer rounded-sm text-xs text-muted-foreground ${focusRing}`}
              >
                Original error
              </summary>
              <div className="mt-1">{raw}</div>
            </details>
          </>
        ) : (
          raw
        )}
      </div>
    </div>
  );
}
