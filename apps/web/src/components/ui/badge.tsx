import type { ReactNode } from "react";

/**
 * Colour families for badges and status pills. The status tokens in
 * globals.css are the one home of these colours (design-system.md).
 */
export type Tone =
  | "neutral"
  | "primary"
  | "passed"
  | "failed"
  | "blocked"
  | "flaky"
  | "running"
  | "queued"
  | "canceled";

/**
 * Class names per tone: a tinted background and border, with the status
 * colour on the icon only, so the label keeps full text contrast (WCAG AA).
 */
export const toneClassName: Record<Tone, { box: string; icon: string }> = {
  neutral: { box: "border-border bg-muted", icon: "text-muted-foreground" },
  primary: { box: "border-primary/30 bg-primary/10", icon: "text-primary" },
  passed: { box: "border-status-passed/40 bg-status-passed/10", icon: "text-status-passed" },
  failed: { box: "border-status-failed/40 bg-status-failed/10", icon: "text-status-failed" },
  blocked: { box: "border-status-blocked/40 bg-status-blocked/10", icon: "text-status-blocked" },
  flaky: { box: "border-status-flaky/40 bg-status-flaky/10", icon: "text-status-flaky" },
  running: { box: "border-status-running/40 bg-status-running/10", icon: "text-status-running" },
  queued: { box: "border-status-queued/40 bg-status-queued/10", icon: "text-status-queued" },
  canceled: {
    box: "border-status-canceled/40 bg-status-canceled/10",
    icon: "text-status-canceled",
  },
};

/** Props of {@link Badge}. */
export interface BadgeProps {
  tone?: Tone;
  /** Leading icon; colour is never the only signal, so pair it with the label. */
  icon?: ReactNode;
  children: ReactNode;
}

/** A small labelled pill: roles, plans, counts, statuses. */
export function Badge({ tone = "neutral", icon, children }: BadgeProps) {
  const { box, icon: iconColor } = toneClassName[tone];
  return (
    <span
      className={`inline-flex items-center gap-1 rounded-full border px-2 py-0.5 text-xs font-medium whitespace-nowrap text-foreground ${box}`}
    >
      {icon ? <span className={`flex ${iconColor}`}>{icon}</span> : null}
      {children}
    </span>
  );
}
