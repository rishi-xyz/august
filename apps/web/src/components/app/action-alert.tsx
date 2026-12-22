import { Alert } from "@/components/ui/alert";

import type { ActionError } from "./session";

/** Why an action (`useAction`) failed, with its request ID; nothing while there is no error. */
export function ActionAlert({ error }: { error: ActionError | null | undefined }) {
  return error ? (
    <Alert tone="error" requestId={error.requestId}>
      {error.message}
    </Alert>
  ) : null;
}
