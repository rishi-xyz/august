/** What the runs pages work out from a run: times, the waterfall, labels. */
import type {
  Finding,
  Phase,
  PhaseStatus,
  Run,
  RunDetail,
  RunFlow,
  RunPhase,
  RunStatus,
} from "@august/shared";

/** The name shown for each phase. */
export const phaseLabels: Record<Phase, string> = {
  boot: "Boot",
  tests: "Your tests",
  flows: "Flows",
  security_static: "Static security",
  security_dynamic: "Dynamic security",
  quality: "Quality",
};

/** The current time; a function so that pages read the clock after their data, not while rendering. */
export function serverNow(): number {
  return Date.now();
}

/** Whether the run is still going. */
export function isLive(run: Run): boolean {
  return run.finished_at === undefined;
}

/** Whether the API still lets a run be stopped (control-plane.md: not once it is triaging). */
export function canStop(run: Run): boolean {
  return run.status === "queued" || run.status === "booting" || run.status === "testing";
}

const ms = (iso: string | undefined): number | undefined =>
  iso === undefined ? undefined : Date.parse(iso);

/** How long the run took, or has taken by `now`; undefined before it starts. */
export function runDuration(run: Run, now: number): number | undefined {
  const start = ms(run.started_at);
  return start === undefined ? undefined : Math.max(0, (ms(run.finished_at) ?? now) - start);
}

/** What started the run and on what: "PR #12", or the branch. */
export function runRef(run: Pick<Run, "branch" | "pr_number">): string {
  return run.pr_number === undefined ? run.branch : `PR #${String(run.pr_number)}`;
}

/** What a run is doing, or how it ended when nothing more precise is known. */
const verdicts: Record<RunStatus, string> = {
  queued: "Waiting to start",
  booting: "Starting the app",
  testing: "Testing the app",
  triaging: "Sorting what it found",
  reporting: "Writing the report",
  passed: "Everything passed",
  failed: "Failed",
  blocked: "Blocked: the app couldn't be tested",
  canceled: "Canceled",
  timed_out: "Ran out of time",
};

const some = (count: number, thing: string): string =>
  `${String(count)} ${thing}${count === 1 ? "" : "s"}`;

/** A run's outcome in a few words, the first thing its page says: "2 of 6 flows failed". */
export function runVerdict(
  { run, phases, flow_runs: flows }: Pick<RunDetail, "run" | "phases" | "flow_runs">,
  findings: Finding[],
): string {
  if (run.status === "passed" && findings.length > 0) {
    return `Passed, with ${some(findings.length, "finding")}`;
  }
  const found = flows.filter((f) => f.mode === "explore").length;
  if (run.status === "passed" && found > 0) {
    return `Passed, with ${some(found, "new flow")} to review`;
  }
  if (run.status !== "failed") {
    return verdicts[run.status];
  }
  const failed = flows.filter((f) => f.status === "failed");
  if (failed.length > 0) {
    return failed.length === 1 && failed[0]
      ? `${failed[0].flow_name} failed`
      : `${String(failed.length)} of ${some(flows.length, "flow")} failed`;
  }
  if (phases.some((p) => p.phase === "tests" && p.status === "failed")) {
    return "Your tests failed";
  }
  return findings.length > 0 ? `Failed on ${some(findings.length, "finding")}` : verdicts.failed;
}

/** At most this many flows are shown with their screenshots on a run's page. */
const maxShown = 3;

/** The flows worth looking at first: those that failed, or else those a run just found. */
export function flowsToShow(flows: RunFlow[]): RunFlow[] {
  const failed = flows.filter((f) => f.status === "failed");
  return (failed.length > 0 ? failed : flows.filter((f) => f.mode === "explore")).slice(
    0,
    maxShown,
  );
}

/** A phase's counts as text, zeros left out: "11 passed · 1 failed". */
export function countsText(summary: RunPhase["summary"]): string {
  return Object.entries(summary)
    .filter(([, value]) => typeof value === "number" && value > 0)
    .map(([key, value]) => {
      const name = key.replaceAll("_", " ");
      return `${String(value)} ${value === 1 ? name.replace(/s$/, "") : name}`;
    })
    .join(" · ");
}

/** The steps of the boot phase in order, as the runner names them (api.md#dry-runs-built-in-58). */
export const bootSteps: readonly { id: string; label: string }[] = [
  { id: "build", label: "Build the image" },
  { id: "services", label: "Start the services" },
  { id: "setup", label: "Run the setup commands" },
  { id: "start", label: "Start the app" },
  { id: "health", label: "Wait until it's healthy" },
];

/** The place in {@link bootSteps} of the step a boot phase is at or stopped at; -1 when it has not said. */
export function bootStepIndex(phase: RunPhase | undefined): number {
  return phase?.phase === "boot" ? bootSteps.findIndex((s) => s.id === phase.summary.step) : -1;
}

/** What the waterfall says below a phase's name: its counts, or the step an unfinished boot is at. */
function phaseNote(phase: RunPhase): string {
  const step = phase.status === "passed" ? undefined : bootSteps[bootStepIndex(phase)];
  return step?.label ?? countsText(phase.summary);
}

/** A phase as the waterfall draws it. "stopped" is a phase its run ended without finishing. */
export interface WaterfallRow {
  phase: Phase;
  status: PhaseStatus | "stopped";
  /** Its counts, or the step an unfinished boot is at; may be empty. */
  note: string;
  /** The bar, in milliseconds from the start of the run; absent when the phase did not run. */
  bar?: { start: number; end: number };
}

/** The waterfall of a run: its rows and how long its time axis is, in milliseconds. */
export interface Waterfall {
  rows: WaterfallRow[];
  length: number;
}

/**
 * Lays a run's phases out on one time axis that begins when the run started
 * (time spent queued is left out, since it could dwarf the phases) and ends
 * when it finished, or at `now` while it is going.
 */
export function waterfall(run: Run, phases: RunPhase[], now: number): Waterfall {
  const times = phases.flatMap((p) => [ms(p.started_at), ms(p.finished_at)]);
  const known = [ms(run.started_at), ...times].filter((t) => t !== undefined);
  const start = known.length > 0 ? Math.min(...known) : now;
  const end = Math.max(ms(run.finished_at) ?? now, ...known);
  return {
    length: Math.max(1, end - start),
    rows: phases.map((p): WaterfallRow => {
      const from = ms(p.started_at);
      const row = { phase: p.phase, note: phaseNote(p) };
      if (p.status === "pending" || p.status === "skipped" || from === undefined) {
        return { ...row, status: p.status };
      }
      const bar = { start: from - start, end: (ms(p.finished_at) ?? end) - start };
      return { ...row, status: p.status === "running" && !isLive(run) ? "stopped" : p.status, bar };
    }),
  };
}

/** Round distances between ticks: 1 s to 30 s, 1 min to 30 min; above that, whole hours. */
const steps = [1000, 60_000].flatMap((unit) => [1, 2, 5, 10, 15, 30].map((n) => n * unit));

/** Where to draw the axis: at most five round times from 0 up to `length`. */
export function axisTicks(length: number): number[] {
  const step = steps.find((s) => length / s <= 4) ?? Math.ceil(length / 4 / 3_600_000) * 3_600_000;
  return Array.from({ length: Math.floor(length / step) + 1 }, (_, i) => i * step);
}
