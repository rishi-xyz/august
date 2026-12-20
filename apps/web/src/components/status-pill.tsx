import type { RunStatus } from "@august/shared";

import { Badge, type Tone } from "@/components/ui/badge";
import {
  AlertIcon,
  BanIcon,
  ClockIcon,
  FailedIcon,
  PassedIcon,
  RunningIcon,
  type IconProps,
} from "@/components/ui/icons";

interface StatusLook {
  label: string;
  tone: Tone;
  Icon: (props: IconProps) => React.JSX.Element;
}

/** How each run status looks: label, colour and icon (design-system.md: never colour alone). */
export const runStatusLook: Record<RunStatus, StatusLook> = {
  queued: { label: "Queued", tone: "queued", Icon: ClockIcon },
  booting: { label: "Booting", tone: "running", Icon: RunningIcon },
  testing: { label: "Testing", tone: "running", Icon: RunningIcon },
  triaging: { label: "Triaging", tone: "running", Icon: RunningIcon },
  reporting: { label: "Reporting", tone: "running", Icon: RunningIcon },
  passed: { label: "Passed", tone: "passed", Icon: PassedIcon },
  failed: { label: "Failed", tone: "failed", Icon: FailedIcon },
  blocked: { label: "Blocked", tone: "blocked", Icon: AlertIcon },
  canceled: { label: "Canceled", tone: "canceled", Icon: BanIcon },
  timed_out: { label: "Timed out", tone: "failed", Icon: ClockIcon },
};

/** Props of {@link StatusPill}. */
export interface StatusPillProps {
  status: RunStatus;
}

/** A run's status as an icon plus label in the status colour; used by lists, headers and the waterfall. */
export function StatusPill({ status }: StatusPillProps) {
  const { label, tone, Icon } = runStatusLook[status];
  return (
    <Badge tone={tone} icon={<Icon className="size-3.5" />}>
      {label}
    </Badge>
  );
}
