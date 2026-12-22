/** What the trends page works out from the metrics: measures, labels, chart geometry. */
import type { MetricsPoint, MetricsRange } from "@august/shared";

import { formatCost, formatDay, formatDuration, formatPercent } from "@/lib/format";

/** The ranges to choose from, in order. */
export const rangeLabels: Record<MetricsRange, string> = {
  week: "Last 7 days",
  month: "Last 30 days",
  quarter: "Last 13 weeks",
};

/** What a measure counts in; decides how it is written and scaled. */
export type Unit = "percent" | "seconds" | "usd" | "count";

/** One thing the trends page follows over time. */
export interface Measure {
  title: string;
  hint: string;
  unit: Unit;
  /** A rate or level is a line; a count per period is bars. */
  shape: "line" | "bars";
  /** The measure in a period; null when no run says anything about it. */
  value: (point: MetricsPoint) => number | null;
}

const share = (part: number, whole: number): number | null => (whole > 0 ? part / whole : null);
const tested = (p: MetricsPoint): number => p.passed + p.failed;

/** The measures, in the order they are shown. */
export const measures: readonly Measure[] = [
  {
    title: "Pass rate",
    hint: "Passed, of the runs that passed or failed",
    unit: "percent",
    shape: "line",
    value: (p) => share(p.passed, tested(p)),
  },
  {
    title: "Flake rate",
    hint: "Runs with a flaky finding, of the runs that passed or failed",
    unit: "percent",
    shape: "line",
    value: (p) => share(p.flaky, tested(p)),
  },
  {
    title: "Median run time",
    hint: "From start to result, of the runs that passed or failed",
    unit: "seconds",
    shape: "line",
    value: (p) => p.median_seconds ?? null,
  },
  {
    title: "Cost per run",
    hint: "AI spend, averaged over all runs",
    unit: "usd",
    shape: "line",
    value: (p) => share(Number(p.cost_usd), p.runs),
  },
  {
    title: "New problems",
    hint: "New findings nobody dismissed, each counted once",
    unit: "count",
    shape: "bars",
    value: (p) => p.new_problems,
  },
];

/** A measure's value as text; "–" when there is none. */
export function formatValue(unit: Unit, value: number | null): string {
  if (value === null) {
    return "–";
  }
  switch (unit) {
    case "percent":
      return formatPercent(value);
    case "seconds":
      return formatDuration(value * 1000);
    case "usd":
      return formatCost(String(value));
    case "count":
      return String(value);
  }
}

/** "3 runs". */
export function runsText(runs: number): string {
  return `${String(runs)} ${runs === 1 ? "run" : "runs"}`;
}

/** The days a period covers: "Dec 17", or "Dec 11 – Dec 17". */
export function periodLabel(point: MetricsPoint, days: number): string {
  const start = Date.parse(point.starts_at);
  const last = new Date(start + (days - 1) * 86_400_000).toISOString();
  return days === 1 ? formatDay(last) : `${formatDay(point.starts_at)} – ${formatDay(last)}`;
}

/** Axis ends for times: halves of them read well too ("30 s" of "1 min"). */
const secondSteps = [2, 10, 20, 60, 120, 240, 600, 1200, 3600, 7200, 14_400];

/** Where a measure's axis ends: a round number, with a round half, that holds every value. */
export function axisMax(unit: Unit, values: readonly (number | null)[]): number {
  if (unit === "percent") {
    return 1;
  }
  const top = Math.max(0, ...values.map((v) => v ?? 0));
  if (unit === "seconds") {
    return secondSteps.find((s) => s >= top) ?? Math.ceil(top / 14_400) * 14_400;
  }
  const smallest = unit === "count" ? 2 : 0.02;
  const power = 10 ** Math.floor(Math.log10(Math.max(top, smallest)));
  const step = [1, 2, 4, 10].find((s) => s * power >= top * (1 - 1e-9)) ?? 10;
  return Math.max(smallest, step * power);
}

/** The values as SVG path data in a 100 × 100 box, broken where there is none. */
export function linePath(values: readonly (number | null)[], max: number): string {
  let pen = "M";
  return values
    .map((value, i) => {
      if (value === null) {
        pen = "M";
        return "";
      }
      const point = `${pen}${centre(i, values.length).toFixed(2)} ${(100 - height(value, max)).toFixed(2)}`;
      pen = "L";
      return point;
    })
    .join("");
}

/** The middle of period `index` of `count`, in percent of the width. */
export function centre(index: number, count: number): number {
  return ((index + 0.5) / count) * 100;
}

/** How high a value reaches, in percent of the height. */
export function height(value: number, max: number): number {
  return (value / max) * 100;
}

/** Points a line alone would not show: those without a neighbour, and the last. */
export function dotIndexes(values: readonly (number | null)[]): number[] {
  const has = (i: number) => (values[i] ?? null) !== null;
  const known = values.map((_, i) => i).filter(has);
  return known.filter((i) => i === known.at(-1) || (!has(i - 1) && !has(i + 1)));
}
