"use client";

import { useEffect, useRef, useState } from "react";

import { Alert } from "@/components/ui/alert";
import { ButtonLink } from "@/components/ui/button-link";
import { Spinner } from "@/components/ui/button";
import { loginPath } from "@/config/routes";
import { browserApi } from "@/lib/api/browser";
import { ApiError } from "@/lib/api/client";
import { errorMessage, errorRequestId } from "@/lib/api/errors";
import { takeFragmentToken, takeReturnTo } from "@/lib/handoff";

type State =
  { step: "verifying" } | { step: "failed"; message: string; requestId?: string | undefined };

/** Why a link failed, in the user's terms. */
function failure(error: unknown): { message: string; requestId?: string | undefined } {
  if (error instanceof ApiError && (error.status === 401 || error.status === 400)) {
    return {
      message:
        "This sign-in link is invalid, already used or expired. Links work once, for 15 minutes.",
    };
  }
  return { message: errorMessage(error), requestId: errorRequestId(error) };
}

/**
 * Exchanges the `#token=…` from the sign-in email for a session
 * (`POST /v1/auth/magic-link/verify`), then goes where the user was headed.
 * The token stays in the fragment, so it never reaches a server log; mail
 * scanners that prefetch the link don't run this script, so they can't use it up.
 */
export function VerifyMagicLink() {
  const [state, setState] = useState<State>({ step: "verifying" });
  const started = useRef(false);

  useEffect(() => {
    // The token is single use: never send it twice (React runs effects twice in development).
    if (started.current) {
      return;
    }
    started.current = true;
    const token = takeFragmentToken();
    if (!token) {
      // Reading the URL is only possible after hydration; this runs once.
      // eslint-disable-next-line react-hooks/set-state-in-effect
      setState({
        step: "failed",
        message: "This page needs the link from your sign-in email. Request a new one.",
      });
      return;
    }
    browserApi(undefined, false)
      .post("/v1/auth/magic-link/verify", { body: { token } })
      .then(() => {
        window.location.replace(takeReturnTo());
      })
      .catch((error: unknown) => {
        setState({ step: "failed", ...failure(error) });
      });
  }, []);

  if (state.step === "verifying") {
    return (
      <p
        role="status"
        className="flex items-center justify-center gap-2 text-sm text-muted-foreground"
      >
        <Spinner />
        Signing you in…
      </p>
    );
  }
  return (
    <div className="grid gap-4">
      <Alert tone="error" requestId={state.requestId}>
        {state.message}
      </Alert>
      <ButtonLink href={loginPath}>Back to sign in</ButtonLink>
    </div>
  );
}
