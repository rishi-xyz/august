import type { PhaseStatus } from "@august/shared";

import type { Tone } from "@/components/ui/badge";
import {
  BanIcon,
  ClockIcon,
  FailedIcon,
  PassedIcon,
  RunningIcon,
  type IconProps,
} from "@/components/ui/icons";

/** How the outcome of a part of a run looks. */
export interface OutcomeLook {
  label: string;
  tone: Tone;
  /** A bar's fill; the same status colour as the icon. */
  bar: string;
  Icon: (props: IconProps) => React.JSX.Element;
}

/** How phases, flows and steps show their outcome. "stopped" is one its run ended without finishing. */
export const outcomeLook: Record<PhaseStatus | "stopped", OutcomeLook> = {
  pending: { label: "Waiting", tone: "queued", bar: "", Icon: ClockIcon },
  running: { label: "Running", tone: "running", bar: "bg-status-running", Icon: RunningIcon },
  passed: { label: "Passed", tone: "passed", bar: "bg-status-passed", Icon: PassedIcon },
  failed: { label: "Failed", tone: "failed", bar: "bg-status-failed", Icon: FailedIcon },
  skipped: { label: "Skipped", tone: "canceled", bar: "", Icon: BanIcon },
  stopped: { label: "Stopped", tone: "canceled", bar: "bg-status-canceled", Icon: BanIcon },
};
