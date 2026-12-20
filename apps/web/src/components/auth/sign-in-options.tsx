import { Alert } from "@/components/ui/alert";
import { buttonClassName } from "@/components/ui/button";
import { GitHubIcon } from "@/components/ui/icons";
import { browserApiBase } from "@/config/api";
import { returnToParam } from "@/config/routes";
import { getFeatures } from "@/lib/api/server";
import { safeReturnTo } from "@/lib/return-to";

import { MagicLinkForm } from "./magic-link-form";

/** Messages for `?error=` values the API redirects back with (auth.LoginErrorURL). */
const loginErrors: Record<string, string> = {
  github: "Signing in with GitHub didn't work. Try again, or use a sign-in link by email.",
};

/** Props of {@link SignInOptions}. */
export interface SignInOptionsProps {
  /** The page's search params: `return_to` and the API's `error`. */
  searchParams: Promise<Record<string, string | string[] | undefined>>;
}

/** The first value of a search param that may repeat. */
function first(value: string | string[] | undefined): string | undefined {
  return Array.isArray(value) ? value[0] : value;
}

/**
 * "Continue with GitHub" (only when the server has GitHub sign-in configured)
 * and the email-link form. Sign-in and sign-up are the same flows: the first
 * sign-in creates the account.
 */
export async function SignInOptions({ searchParams }: SignInOptionsProps) {
  const params = await searchParams;
  const returnTo = safeReturnTo(first(params[returnToParam]));
  const error = first(params.error);
  const features = await getFeatures();
  const githubHref = `${browserApiBase}/v1/auth/github/start?${new URLSearchParams({ [returnToParam]: returnTo }).toString()}`;
  return (
    <div className="grid gap-6">
      {error ? <Alert tone="error">{loginErrors[error] ?? loginErrors.github}</Alert> : null}
      {features.github_sign_in ? (
        <>
          {/* A plain navigation: the API redirects to GitHub and back. */}
          <a href={githubHref} className={`${buttonClassName("primary")} w-full`}>
            <GitHubIcon className="size-5" />
            Continue with GitHub
          </a>
          <div className="flex items-center gap-3 text-xs text-muted-foreground">
            <span className="h-px flex-1 bg-border" />
            or
            <span className="h-px flex-1 bg-border" />
          </div>
        </>
      ) : null}
      <MagicLinkForm
        returnTo={returnTo}
        variant={features.github_sign_in ? "secondary" : "primary"}
      />
      {features.github_sign_in ? null : (
        <p className="text-center text-xs text-muted-foreground">
          GitHub sign-in isn&apos;t set up on this server, so sign in with an email link.
        </p>
      )}
    </div>
  );
}

/** Placeholder for {@link SignInOptions} while the server is asked which options exist. */
export function SignInOptionsSkeleton() {
  return (
    <div aria-busy="true" className="grid gap-4">
      <div className="h-11 rounded-md bg-muted" />
      <div className="h-10 rounded-md bg-muted" />
      <span className="sr-only">Loading sign-in options…</span>
    </div>
  );
}
