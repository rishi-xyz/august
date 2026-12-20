"use client";

import { Button } from "@/components/ui/button";
import { ErrorState } from "@/components/ui/states";
import { errorMessage, errorRequestId } from "@/lib/api/errors";

/** Props Next.js passes to an error boundary. */
interface ErrorProps {
  error: unknown;
  retry: () => void;
}

/** An org page that failed to load: the message, the request ID or digest, and a retry. */
export default function OrgError({ error, retry }: ErrorProps) {
  const digest =
    typeof error === "object" && error !== null && "digest" in error
      ? String(error.digest)
      : undefined;
  return (
    <ErrorState
      title="This page didn't load"
      message={errorMessage(error)}
      requestId={errorRequestId(error) ?? digest}
      action={
        <Button variant="secondary" size="sm" onClick={retry}>
          Try again
        </Button>
      }
    />
  );
}
