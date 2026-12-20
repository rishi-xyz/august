/**
 * Where to go after sign-in. The API applies the same rule to GitHub's
 * `return_to` (backend/internal/auth SafeReturnTo); this copy keeps the
 * dashboard from navigating to another site before the API is involved.
 */
import { appHomePath, loginPath, returnToParam } from "@/config/routes";

/** Keeps a same-site path ("/acme/runs?x=1"); anything else becomes the app home. */
export function safeReturnTo(value: string | null | undefined): string {
  if (
    !value?.startsWith("/") ||
    value.startsWith("//") ||
    value.startsWith("/\\") ||
    /[\r\n\t]/.test(value) ||
    value.length > 512
  ) {
    return appHomePath;
  }
  return value;
}

/** The sign-in URL that comes back to `returnTo` afterwards. */
export function loginUrl(returnTo?: string): string {
  if (returnTo === undefined || safeReturnTo(returnTo) === appHomePath) {
    return loginPath;
  }
  return `${loginPath}?${new URLSearchParams({ [returnToParam]: returnTo }).toString()}`;
}
