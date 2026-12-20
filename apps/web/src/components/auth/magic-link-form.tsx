"use client";

import { useState, useTransition, type SubmitEvent } from "react";

import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Field, Input } from "@/components/ui/field";
import { MailIcon } from "@/components/ui/icons";
import { browserApi } from "@/lib/api/browser";
import { errorMessage, errorRequestId } from "@/lib/api/errors";
import { formText } from "@/lib/forms";
import { handoffKeys, remember } from "@/lib/handoff";

/** Props of {@link MagicLinkForm}. */
export interface MagicLinkFormProps {
  /** The page to land on after the link signs the user in. */
  returnTo: string;
  /** Primary when it is the only way in; secondary under "Continue with GitHub". */
  variant?: "primary" | "secondary";
}

type State =
  | { step: "form"; error?: { message: string; requestId?: string | undefined } }
  | { step: "sent"; email: string };

/**
 * Asks for an email address and sends a one-time sign-in link
 * (`POST /v1/auth/magic-link`). The API answers the same whether or not an
 * account exists, so the confirmation never says which.
 */
export function MagicLinkForm({ returnTo, variant = "primary" }: MagicLinkFormProps) {
  const [state, setState] = useState<State>({ step: "form" });
  const [pending, startTransition] = useTransition();

  function submit(event: SubmitEvent<HTMLFormElement>) {
    event.preventDefault();
    const email = formText(event.currentTarget, "email");
    startTransition(async () => {
      try {
        await browserApi(undefined, false).post("/v1/auth/magic-link", { body: { email } });
      } catch (error) {
        setState({
          step: "form",
          error: { message: errorMessage(error), requestId: errorRequestId(error) },
        });
        return;
      }
      remember(handoffKeys.returnTo, returnTo);
      setState({ step: "sent", email });
    });
  }

  if (state.step === "sent") {
    return (
      <div className="grid gap-4">
        <Alert tone="success" title="Check your email">
          If <strong className="font-medium">{state.email}</strong> can sign in, a link is on its
          way. It works once, for 15 minutes.
        </Alert>
        <Button
          variant="ghost"
          size="sm"
          onClick={() => {
            setState({ step: "form" });
          }}
        >
          Use a different address
        </Button>
      </div>
    );
  }

  return (
    <form onSubmit={submit} className="grid gap-4">
      <Field id="email" label="Work email">
        <Input
          id="email"
          name="email"
          type="email"
          autoComplete="email"
          inputMode="email"
          required
          maxLength={254}
          placeholder="you@company.com"
        />
      </Field>
      {state.error ? (
        <Alert tone="error" requestId={state.error.requestId}>
          {state.error.message}
        </Alert>
      ) : null}
      <Button type="submit" variant={variant} pending={pending}>
        {pending ? null : <MailIcon className="size-4" />}
        Email me a sign-in link
      </Button>
    </form>
  );
}
