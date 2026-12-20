"use client";

import type { Me } from "@august/shared";
import { useEffect, useRef, useState, useTransition } from "react";

import { SessionProvider } from "@/components/app/session";
import { SignOutButton } from "@/components/app/sign-out-button";
import { Alert } from "@/components/ui/alert";
import { Button, Spinner } from "@/components/ui/button";
import { ButtonLink } from "@/components/ui/button-link";
import { acceptInvitePath, orgPath } from "@/config/routes";
import { browserApi } from "@/lib/api/browser";
import { ApiError } from "@/lib/api/client";
import { errorMessage, errorRequestId } from "@/lib/api/errors";
import { forget, handoffKeys, peek, remember, takeFragmentToken } from "@/lib/handoff";
import { loginUrl } from "@/lib/return-to";

type State =
  | { step: "loading" }
  | { step: "no-token" }
  | { step: "signed-out" }
  | { step: "failed"; message: string; requestId?: string | undefined }
  | {
      step: "ready";
      me: Me;
      token: string;
      error?: { message: string; requestId?: string | undefined };
    };

/**
 * Joins an org with the `#token=…` from an invite email
 * (`POST /v1/invites/accept`). The API only accepts it from the invited
 * address, so a signed-out visitor is sent to sign in first; the token waits
 * in localStorage for their return.
 */
export function AcceptInvite() {
  const [state, setState] = useState<State>({ step: "loading" });
  const [pending, startTransition] = useTransition();
  const started = useRef(false);

  useEffect(() => {
    if (started.current) {
      return;
    }
    started.current = true;
    const fromLink = takeFragmentToken();
    if (fromLink) {
      remember(handoffKeys.invite, fromLink);
    }
    const token = fromLink ?? peek(handoffKeys.invite);
    if (!token) {
      // The URL is only readable after hydration; this runs once.
      // eslint-disable-next-line react-hooks/set-state-in-effect
      setState({ step: "no-token" });
      return;
    }
    browserApi(undefined, false)
      .get("/v1/me")
      .then((me) => {
        setState({ step: "ready", me, token });
      })
      .catch((error: unknown) => {
        if (error instanceof ApiError && error.status === 401) {
          setState({ step: "signed-out" });
          return;
        }
        setState({
          step: "failed",
          message: errorMessage(error),
          requestId: errorRequestId(error),
        });
      });
  }, []);

  if (state.step === "loading") {
    return (
      <p
        role="status"
        className="flex items-center justify-center gap-2 text-sm text-muted-foreground"
      >
        <Spinner />
        Checking your invite…
      </p>
    );
  }
  if (state.step === "no-token") {
    return (
      <Alert tone="error">
        This page needs the link from your invite email. Open the email again, or ask an admin to
        resend the invite.
      </Alert>
    );
  }
  if (state.step === "failed") {
    return (
      <Alert tone="error" requestId={state.requestId}>
        {state.message}
      </Alert>
    );
  }
  if (state.step === "signed-out") {
    return (
      <div className="grid gap-4">
        <p className="text-center text-sm text-muted-foreground">
          Sign in with the email address the invite was sent to. You&apos;ll come back here to join.
        </p>
        <ButtonLink href={loginUrl(acceptInvitePath)}>Sign in to accept</ButtonLink>
      </div>
    );
  }

  const { me, token, error } = state;
  function accept() {
    startTransition(async () => {
      try {
        const org = await browserApi(me.csrf_token, false).post("/v1/invites/accept", {
          body: { token },
        });
        forget(handoffKeys.invite);
        window.location.assign(orgPath(org.slug));
      } catch (e) {
        if (e instanceof ApiError && e.status === 404) {
          forget(handoffKeys.invite);
        }
        setState({
          step: "ready",
          me,
          token,
          error: { message: errorMessage(e), requestId: errorRequestId(e) },
        });
      }
    });
  }

  return (
    <SessionProvider value={{ user: me.user, orgs: me.orgs, csrfToken: me.csrf_token }}>
      <div className="grid gap-4">
        <p className="text-center text-sm text-muted-foreground">
          You&apos;re signed in as{" "}
          <strong className="font-medium text-foreground">{me.user.email}</strong>.
        </p>
        {error ? (
          <Alert tone="error" requestId={error.requestId}>
            {error.message}
          </Alert>
        ) : null}
        <Button pending={pending} onClick={accept}>
          Accept invite
        </Button>
        <div className="flex justify-center">
          <SignOutButton className="flex items-center gap-2 text-sm text-muted-foreground underline-offset-4 hover:underline" />
        </div>
      </div>
    </SessionProvider>
  );
}
