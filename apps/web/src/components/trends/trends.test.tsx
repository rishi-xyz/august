import type { MetricsPoint } from "@august/shared";
import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";

import {
  axisMax,
  dotIndexes,
  formatValue,
  linePath,
  measures,
  periodLabel,
  type Unit,
} from "@/lib/trends";

import { Trends } from "./trends";

const quiet: MetricsPoint = {
  starts_at: "2026-12-21T00:00:00Z",
  runs: 0,
  passed: 0,
  failed: 0,
  flaky: 0,
  cost_usd: "0.000000",
  new_problems: 0,
};
const busy: MetricsPoint = {
  starts_at: "2026-12-22T00:00:00Z",
  runs: 5,
  passed: 3,
  failed: 1,
  flaky: 1,
  median_seconds: 95,
  cost_usd: "0.600000",
  new_problems: 2,
};

describe("measures", () => {
  it("rates tested runs only, spreads the cost over all, and says when there is nothing", () => {
    const texts = (p: MetricsPoint) => measures.map((m) => formatValue(m.unit, m.value(p)));
    expect(texts(busy)).toEqual(["75%", "25%", "1 min 35 s", "$0.12", "2"]);
    expect(texts(quiet)).toEqual(["–", "–", "–", "–", "0"]);
  });

  it("names a day or the days of a week", () => {
    expect(periodLabel(busy, 1)).toBe("Dec 22");
    expect(periodLabel(busy, 7)).toBe("Dec 22 – Dec 28");
  });
});

describe("chart geometry", () => {
  it.each<[Unit, (number | null)[], number]>([
    ["percent", [0.2], 1],
    ["count", [], 2],
    ["count", [3, null], 4],
    ["count", [11], 20],
    ["count", [100], 100],
    ["usd", [0.12], 0.2],
    ["usd", [0], 0.02],
    ["seconds", [95], 120],
    ["seconds", [30_000], 43_200],
  ])("ends the %s axis for %j at %d", (unit, values, max) => {
    expect(axisMax(unit, values)).toBeCloseTo(max, 9);
  });

  it("breaks the line where there is no data and dots what it cannot show", () => {
    expect(linePath([0, 1, null, 0.5], 1)).toBe("M12.50 100.00L37.50 0.00M87.50 50.00");
    expect(dotIndexes([1, null, 0, 1, null, null])).toEqual([0, 3]);
    expect(dotIndexes([null])).toEqual([]);
  });
});

describe("Trends", () => {
  it("shows the range's figures and every period in a table", () => {
    const html = renderToStaticMarkup(
      <Trends metrics={{ bucket_days: 1, kept_days: 7, total: busy, points: [quiet, busy] }} />,
    );
    for (const text of ["Median run time", "1 min 35 s", "1 blocked or timed out", "Dec 21"]) {
      expect(html).toContain(text);
    }
    expect(html).toContain('aria-valuetext="Dec 22: 75%, 5 runs"');
  });
});
