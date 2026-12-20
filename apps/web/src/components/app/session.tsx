"use client";

import type { Org, User } from "@august/shared";
import { useRouter } from "next/navigation";
import { createContext, use, useMemo, useState, useTransition, type ReactNode } from "react";

import { browserApi } from "@/lib/api/browser";
import type { ApiClient } from "@/lib/api/client";
import { errorMessage, errorRequestId } from "@/lib/api/errors";

/** What client components know about the visitor, loaded once by the layout from `GET /v1/me`. */
export interface SessionValue {
  user: User;
  /** Every org the user belongs to, with their role and capabilities in each. */
  orgs: Org[];
  /** Sent as `X-CSRF-Token` by {@link useApi} on mutations. */
  csrfToken: string;
}

const SessionContext = createContext<SessionValue | null>(null);
const OrgContext = createContext<Org | null>(null);

/** Props of {@link SessionProvider}. */
export interface SessionProviderProps {
  value: SessionValue;
  /** The org of the current `/[org]` route, if any. */
  org?: Org;
  children: ReactNode;
}

/** Hands the session (and the current org) from the server layout to client components. */
export function SessionProvider({ value, org, children }: SessionProviderProps) {
  return (
    <SessionContext value={value}>
      <OrgContext value={org ?? null}>{children}</OrgContext>
    </SessionContext>
  );
}

/** The signed-in user's session. Only inside a {@link SessionProvider}. */
export function useSession(): SessionValue {
  const value = use(SessionContext);
  if (!value) {
    throw new Error("useSession needs a SessionProvider (the app layouts render one)");
  }
  return value;
}

/** The org of the current route, with the caller's role and capabilities. Only under `/[org]`. */
export function useOrg(): Org {
  const org = use(OrgContext);
  if (!org) {
    throw new Error("useOrg is only available under /[org]");
  }
  return org;
}

/** A browser API client that sends the session's CSRF token and redirects to sign-in on 401. */
export function useApi(): ApiClient {
  const { csrfToken } = useSession();
  return useMemo(() => browserApi(csrfToken), [csrfToken]);
}

/** A failed action as shown to the user. */
export interface ActionError {
  message: string;
  requestId?: string | undefined;
}

/** State and runner returned by {@link useAction}. */
export interface Action {
  pending: boolean;
  error: ActionError | null;
  /** Runs `fn`; on success calls `onSuccess` (if any) and refreshes the server components. */
  run: (fn: () => Promise<unknown>, onSuccess?: () => void) => void;
  /** Clears the error, e.g. when the user edits the form again. */
  reset: () => void;
}

/**
 * Runs a mutation from a client component: tracks pending state, maps errors
 * to user-facing messages in one place, and re-renders the page's server data
 * afterwards with `router.refresh()`.
 */
export function useAction(): Action {
  const router = useRouter();
  const [pending, startTransition] = useTransition();
  const [error, setError] = useState<ActionError | null>(null);
  return {
    pending,
    error,
    reset: () => {
      setError(null);
    },
    run: (fn, onSuccess) => {
      setError(null);
      startTransition(async () => {
        try {
          await fn();
        } catch (e) {
          setError({ message: errorMessage(e), requestId: errorRequestId(e) });
          return;
        }
        onSuccess?.();
        router.refresh();
      });
    },
  };
}
