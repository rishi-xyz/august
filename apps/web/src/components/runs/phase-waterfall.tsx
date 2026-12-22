"use client";

import type { Run, RunPhase } from "@august/shared";

import { toneClassName, type Tone } from "@/components/ui/badge";
import {
  BanIcon,
  ClockIcon,
  FailedIcon,
  PassedIcon,
  RunningIcon,
  type IconProps,
} from "@/components/ui/icons";
import { Table, Td, Th } from "@/components/ui/table";
import { formatDuration } from "@/lib/format";
import { axisTicks, isLive, phaseLabels, waterfall, type WaterfallRow } from "@/lib/runs";

import { useNow } from "./use-now";

interface Look {
  label: string;
  tone: Tone;
  /** The bar's fill; the same status colour as the icon. */
  bar: string;
  Icon: (props: IconProps) => React.JSX.Element;
}

const looks: Record<WaterfallRow["status"], Look> = {
  pending: { label: "Waiting", tone: "queued", bar: "", Icon: ClockIcon },
  running: { label: "Running", tone: "running", bar: "bg-status-running", Icon: RunningIcon },
  passed: { label: "Passed", tone: "passed", bar: "bg-status-passed", Icon: PassedIcon },
  failed: { label: "Failed", tone: "failed", bar: "bg-status-failed", Icon: FailedIcon },
  skipped: { label: "Skipped", tone: "canceled", bar: "", Icon: BanIcon },
  stopped: { label: "Stopped", tone: "canceled", bar: "bg-status-canceled", Icon: BanIcon },
};

/** Props of {@link PhaseWaterfall}. */
export interface PhaseWaterfallProps {
  run: Run;
  phases: RunPhase[];
  /** The server's time when the data was read; bars of a live run grow from there. */
  now: number;
}

/**
 * A run's phases on one time axis: when each ran and for how long. A table,
 * so every value the bars show is also text; colour only repeats the status.
 */
export function PhaseWaterfall({ run, phases, now: serverTime }: PhaseWaterfallProps) {
  const now = useNow(serverTime, isLive(run));
  const { rows, length } = waterfall(run, phases, now);
  const ticks = axisTicks(length);
  const at = (t: number) => `${String((t / length) * 100)}%`;
  return (
    <Table caption="Phases of the run">
      <thead>
        <tr>
          <Th>Phase</Th>
          <Th>Status</Th>
          <Th className="text-right">Time</Th>
          <Th className="hidden w-1/2 md:table-cell">
            <span className="sr-only">Timeline</span>
            <span aria-hidden="true" className="relative block h-4 font-normal normal-case">
              {ticks.map((t) => (
                <span
                  key={t}
                  className={`absolute tabular-nums ${t === 0 ? "" : t / length > 0.93 ? "-translate-x-full" : "-translate-x-1/2"}`}
                  style={{ left: at(t) }}
                >
                  {t === 0 ? "0" : formatDuration(t)}
                </span>
              ))}
            </span>
          </Th>
        </tr>
      </thead>
      <tbody>
        {rows.map(({ phase, status, counts, bar }) => {
          const { label, tone, bar: fill, Icon } = looks[status];
          return (
            <tr key={phase}>
              <Td>
                <span className="font-medium whitespace-nowrap">{phaseLabels[phase]}</span>
                {counts ? (
                  <span className="block text-xs text-muted-foreground">{counts}</span>
                ) : null}
              </Td>
              <Td>
                <span className="flex items-center gap-1.5 whitespace-nowrap">
                  <Icon className={`size-4 ${toneClassName[tone].icon}`} />
                  {label}
                </span>
              </Td>
              <Td className="text-right whitespace-nowrap tabular-nums">
                {bar ? formatDuration(bar.end - bar.start) : "–"}
              </Td>
              <Td className="hidden md:table-cell">
                <div aria-hidden="true" className="relative h-6">
                  {ticks.map((t) => (
                    <span
                      key={t}
                      className="absolute inset-y-0 w-px bg-border"
                      style={{ left: at(t) }}
                    />
                  ))}
                  {bar ? (
                    <span
                      title={`${phaseLabels[phase]}: ${formatDuration(bar.start)} to ${formatDuration(bar.end)} into the run`}
                      className="absolute inset-y-0 flex min-w-1 items-center"
                      style={{ left: at(bar.start), width: at(bar.end - bar.start) }}
                    >
                      <span className={`h-3 w-full rounded-sm ${fill}`} />
                    </span>
                  ) : null}
                </div>
              </Td>
            </tr>
          );
        })}
      </tbody>
    </Table>
  );
}
