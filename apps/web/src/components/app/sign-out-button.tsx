"use client";

import { SignOutIcon } from "@/components/ui/icons";
import { loginPath } from "@/config/routes";

import { useAction, useApi } from "./session";

/** Props of {@link SignOutButton}. */
export interface SignOutButtonProps {
  className?: string;
}

/** Ends the session (`POST /v1/auth/logout`) and goes to the sign-in page. */
export function SignOutButton({ className = "" }: SignOutButtonProps) {
  const api = useApi();
  const { pending, error, run } = useAction();
  return (
    <>
      <button
        type="button"
        className={className}
        disabled={pending}
        onClick={() => {
          run(
            () => api.post("/v1/auth/logout"),
            () => {
              window.location.assign(loginPath);
            },
          );
        }}
      >
        <SignOutIcon className="size-4" />
        {pending ? "Signing out…" : "Sign out"}
      </button>
      {error ? (
        <p role="alert" className="px-3 py-1 text-xs text-status-failed">
          {error.message}
        </p>
      ) : null}
    </>
  );
}
