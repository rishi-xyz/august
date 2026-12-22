"use client";

import { useState } from "react";

import {
  axisMax,
  centre,
  dotIndexes,
  formatValue,
  height,
  linePath,
  type Measure,
} from "@/lib/trends";

/** One period of a {@link TrendChart}. */
export interface TrendPoint {
  /** The days it covers. */
  label: string;
  /** null leaves a gap: no run says anything about the measure. */
  value: number | null;
  /** What the value rests on: "5 runs". */
  note: string;
}

/** Props of {@link TrendChart}. */
export interface TrendChartProps extends Pick<Measure, "title" | "unit" | "shape"> {
  points: TrendPoint[];
}

/**
 * One measure over time, as a line or bars on an axis from zero. Pointing at
 * a period, or the arrow keys, show its value; the page's table has them all.
 */
export function TrendChart({ title, unit, shape, points }: TrendChartProps) {
  const [active, setActive] = useState<number | null>(null);
  const values = points.map((p) => p.value);
  const max = axisMax(unit, values);
  const at = active === null ? undefined : points[active];
  const text = (p: TrendPoint | undefined) =>
    p ? `${p.label}: ${p.value === null ? "no data" : formatValue(unit, p.value)}, ${p.note}` : "";
  const x = active === null ? 0 : centre(active, points.length);
  const side = x < 25 ? "" : x > 75 ? "-translate-x-full" : "-translate-x-1/2";
  return (
    <div className="grid grid-cols-[auto_minmax(0,1fr)] gap-x-2 text-xs text-muted-foreground tabular-nums">
      <div aria-hidden className="flex h-36 flex-col items-end justify-between">
        {[max, max / 2, 0].map((tick) => (
          <span key={tick} className="-my-2 leading-4 whitespace-nowrap">
            {tick === 0 ? "0" : formatValue(unit, tick)}
          </span>
        ))}
      </div>
      <div
        className="relative h-36 rounded-sm has-focus-visible:ring-2 has-focus-visible:ring-ring has-focus-visible:ring-offset-2 has-focus-visible:ring-offset-card"
        onPointerMove={(e) => {
          const box = e.currentTarget.getBoundingClientRect();
          const index = Math.floor(((e.clientX - box.left) / box.width) * points.length);
          setActive(Math.min(Math.max(index, 0), points.length - 1));
        }}
        onPointerLeave={() => {
          setActive(null);
        }}
      >
        {["top-0", "top-1/2", "bottom-0"].map((place) => (
          <div
            key={place}
            aria-hidden
            className={`absolute inset-x-0 border-t border-border ${place}`}
          />
        ))}
        {active === null || shape === "bars" ? null : (
          <div
            aria-hidden
            className="absolute inset-y-0 w-px bg-muted-foreground/50"
            style={{ left: `${String(x)}%` }}
          />
        )}
        {shape === "bars" ? (
          points.map((p, i) => (
            <div
              key={p.label}
              aria-hidden
              className="absolute bottom-0 flex justify-center px-px"
              style={{
                left: `${String((i / points.length) * 100)}%`,
                width: `${String(100 / points.length)}%`,
                height: `${String(height(p.value ?? 0, max))}%`,
              }}
            >
              <div
                className={`w-full max-w-6 rounded-t-sm ${i === active ? "bg-primary/80" : "bg-primary"}`}
              />
            </div>
          ))
        ) : (
          <>
            <svg
              aria-hidden
              viewBox="0 0 100 100"
              preserveAspectRatio="none"
              className="absolute inset-0 size-full overflow-visible fill-none stroke-primary"
            >
              <path
                d={linePath(values, max)}
                strokeWidth={2}
                strokeLinecap="round"
                strokeLinejoin="round"
                vectorEffect="non-scaling-stroke"
              />
            </svg>
            {[...new Set([...dotIndexes(values), ...(active === null ? [] : [active])])].map((i) =>
              values[i] === null || values[i] === undefined ? null : (
                <div
                  key={i}
                  aria-hidden
                  className="absolute size-2 -translate-x-1/2 translate-y-1/2 rounded-full bg-primary ring-2 ring-card"
                  style={{
                    left: `${String(centre(i, points.length))}%`,
                    bottom: `${String(height(values[i], max))}%`,
                  }}
                />
              ),
            )}
          </>
        )}
        {at ? (
          <div
            aria-hidden
            className={`pointer-events-none absolute -top-2 z-10 -translate-y-full rounded-md border border-border bg-background px-2.5 py-1.5 whitespace-nowrap shadow-md ${side}`}
            style={{ left: `${String(x)}%` }}
          >
            <strong className="block text-sm font-semibold text-foreground">
              {at.value === null ? "No data" : formatValue(unit, at.value)}
            </strong>
            {at.label} · {at.note}
          </div>
        ) : null}
        <input
          type="range"
          className="sr-only"
          aria-label={`${title} by period`}
          aria-valuetext={text(points[active ?? points.length - 1])}
          min={0}
          max={points.length - 1}
          value={active ?? points.length - 1}
          onChange={(e) => {
            setActive(e.target.valueAsNumber);
          }}
          onFocus={() => {
            setActive(points.length - 1);
          }}
          onBlur={() => {
            setActive(null);
          }}
        />
      </div>
      <div aria-hidden className="col-start-2 mt-1.5 flex justify-between">
        <span>{points[0]?.label}</span>
        <span>{points.at(-1)?.label}</span>
      </div>
    </div>
  );
}
