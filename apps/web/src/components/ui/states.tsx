import type { ReactNode } from "react";

import { AlertIcon } from "./icons";

/** Props of {@link EmptyState}. */
export interface EmptyStateProps {
  title: string;
  description?: string;
  /** The next action, e.g. a button that creates the first item (dashboard.md). */
  action?: ReactNode;
  icon?: ReactNode;
}

/** What a page or section shows when it has nothing yet, with the next step. */
export function EmptyState({ title, description, action, icon }: EmptyStateProps) {
  return (
    <div className="flex flex-col items-center gap-3 rounded-lg border border-dashed border-border px-6 py-12 text-center in-data-panel:border-0 in-data-panel:py-6">
      {icon ? <div className="text-muted-foreground">{icon}</div> : null}
      <h2 className="text-base font-semibold">{title}</h2>
      {description ? <p className="max-w-md text-sm text-muted-foreground">{description}</p> : null}
      {action ? <div className="mt-2">{action}</div> : null}
    </div>
  );
}

/** Props of {@link ErrorState}. */
export interface ErrorStateProps {
  title?: string;
  message: string;
  /** The API request ID, for support (dashboard.md: error states show it). */
  requestId?: string | undefined;
  /** A retry control, e.g. a button calling the error boundary's `retry`. */
  action?: ReactNode;
}

/** A failed page or section: what went wrong, a retry, and the request ID. */
export function ErrorState({
  title = "Something went wrong",
  message,
  requestId,
  action,
}: ErrorStateProps) {
  return (
    <div
      role="alert"
      className="flex flex-col items-center gap-3 rounded-lg border border-status-failed/40 px-6 py-12 text-center"
    >
      <AlertIcon className="size-6 text-status-failed" />
      <h2 className="text-base font-semibold">{title}</h2>
      <p className="max-w-md text-sm text-muted-foreground">{message}</p>
      {requestId ? (
        <p className="text-xs text-muted-foreground">
          Request ID: <span className="font-mono">{requestId}</span>
        </p>
      ) : null}
      {action ? <div className="mt-2">{action}</div> : null}
    </div>
  );
}

/** Props of {@link Skeleton}. */
export interface SkeletonProps {
  /** Size classes, e.g. `h-4 w-32`. */
  className?: string;
}

/** A grey placeholder block for loading layouts (no animation under reduced motion). */
export function Skeleton({ className = "h-4 w-full" }: SkeletonProps) {
  return (
    <div
      aria-hidden="true"
      className={`animate-pulse rounded-md bg-muted motion-reduce:animate-none ${className}`}
    />
  );
}
