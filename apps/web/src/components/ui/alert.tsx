import type { ReactNode } from "react";

import { FailedIcon, InfoIcon, PassedIcon } from "./icons";

/** What an {@link Alert} reports. */
export type AlertTone = "error" | "success" | "info";

const tones: Record<AlertTone, { box: string; Icon: typeof InfoIcon }> = {
  error: { box: "border-status-failed/40 bg-status-failed/10", Icon: FailedIcon },
  success: { box: "border-status-passed/40 bg-status-passed/10", Icon: PassedIcon },
  info: { box: "border-border bg-muted", Icon: InfoIcon },
};

/** Props of {@link Alert}. */
export interface AlertProps {
  tone?: AlertTone;
  title?: string;
  children?: ReactNode;
  /** The API request ID behind an error, shown for support. */
  requestId?: string | undefined;
}

/**
 * An inline message. Errors use `role="alert"` so a failed submit is
 * announced; other tones use `role="status"`.
 */
export function Alert({ tone = "info", title, children, requestId }: AlertProps) {
  const { box, Icon } = tones[tone];
  return (
    <div
      role={tone === "error" ? "alert" : "status"}
      className={`flex gap-3 rounded-md border p-3 text-sm ${box}`}
    >
      <Icon className="mt-0.5 size-4 shrink-0" />
      <div className="grid gap-1">
        {title ? <p className="font-medium">{title}</p> : null}
        {children ? <div>{children}</div> : null}
        {requestId ? (
          <p className="text-xs text-muted-foreground">
            Request ID: <span className="font-mono">{requestId}</span>
          </p>
        ) : null}
      </div>
    </div>
  );
}
