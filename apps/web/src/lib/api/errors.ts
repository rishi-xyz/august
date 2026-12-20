/**
 * User-facing wording for failed API calls, mapped in one place
 * (typescript.md: "User-facing error messages are mapped in one place").
 */
import { ApiError } from "./client";

const byStatus: Record<number, string> = {
  0: "Couldn't reach August. Check your connection and try again.",
  401: "Your session has ended. Sign in again.",
  403: "You don't have permission to do that.",
  404: "We couldn't find that. It may have been removed.",
  409: "That conflicts with the current state. Refresh and try again.",
  429: "Too many attempts. Wait a few minutes and try again.",
};

/** A sentence to show the user for any thrown value. Problem details from the API win. */
export function errorMessage(error: unknown): string {
  if (error instanceof ApiError) {
    if (error.status >= 500) {
      return "Something went wrong on our side. Try again in a moment.";
    }
    return error.problem?.detail ?? byStatus[error.status] ?? error.message;
  }
  return "Something went wrong. Try again.";
}

/** The API's request ID behind a failure, if there is one, for support. */
export function errorRequestId(error: unknown): string | undefined {
  return error instanceof ApiError ? error.requestId : undefined;
}
