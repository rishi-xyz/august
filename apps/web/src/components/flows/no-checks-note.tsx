import type { StepResult } from "@august/shared";

import { Alert } from "@/components/ui/alert";
import { checksSomething } from "@/lib/steps";

/** Warns that a flow, planned or played, checks no result; nothing when it does. */
export function NoChecksNote({ steps }: { steps: readonly Pick<StepResult, "action">[] }) {
  return checksSomething(steps) ? null : (
    <Alert title="This flow never checks a result">
      It fails only when a step can&apos;t be done, so it can pass while the app is broken.
    </Alert>
  );
}
