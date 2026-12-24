import type { Metrics, MetricsPoint } from "@august/shared";

import { Panel } from "@/components/ui/page-header";
import { focusRing } from "@/components/ui/styles";
import { Table, Td, Th } from "@/components/ui/table";
import { formatValue, measures, periodLabel, runsText } from "@/lib/trends";

import { TrendChart } from "./trend-chart";

/** How many of a period's runs tested nothing. */
function untested({ runs, passed, failed }: MetricsPoint): number {
  return runs - passed - failed;
}

/** The whole range in figures, a chart per measure, and every number in a table. */
export function Trends({ metrics }: { metrics: Metrics }) {
  const { total, points, bucket_days: days } = metrics;
  return (
    <>
      <dl className="grid grid-cols-2 gap-px overflow-hidden rounded-lg border border-border bg-border sm:grid-cols-3 xl:grid-cols-6">
        <Figure
          label="Runs"
          value={String(total.runs)}
          note={untested(total) > 0 ? `${String(untested(total))} blocked or timed out` : undefined}
        />
        {measures.map(({ title, unit, value }) => (
          <Figure key={title} label={title} value={formatValue(unit, value(total))} />
        ))}
      </dl>
      <div className="grid gap-6 *:last:odd:col-span-full xl:grid-cols-2">
        {measures.map(({ title, hint, unit, shape, value }) => (
          <Panel key={title} title={title} description={hint}>
            <TrendChart
              title={title}
              unit={unit}
              shape={shape}
              points={points.map((p) => ({
                label: periodLabel(p, days),
                value: value(p),
                note: runsText(p.runs),
              }))}
            />
          </Panel>
        ))}
      </div>
      <details>
        <summary className={`w-fit cursor-pointer rounded-sm text-sm font-medium ${focusRing}`}>
          Show all numbers
        </summary>
        <div className="mt-3">
          <Table caption="Trends by period">
            <thead>
              <tr>
                <Th>{days === 1 ? "Day (UTC)" : "Week (UTC)"}</Th>
                <Th className="text-right">Runs</Th>
                {measures.map(({ title }) => (
                  <Th key={title} className="text-right">
                    {title}
                  </Th>
                ))}
              </tr>
            </thead>
            <tbody>
              {points.toReversed().map((p) => (
                <tr key={p.starts_at}>
                  <Td className="whitespace-nowrap">{periodLabel(p, days)}</Td>
                  <Td className="text-right tabular-nums">{p.runs}</Td>
                  {measures.map(({ title, unit, value }) => (
                    <Td key={title} className="text-right whitespace-nowrap tabular-nums">
                      {formatValue(unit, value(p))}
                    </Td>
                  ))}
                </tr>
              ))}
            </tbody>
          </Table>
        </div>
      </details>
    </>
  );
}

function Figure({
  label,
  value,
  note,
}: {
  label: string;
  value: string;
  note?: string | undefined;
}) {
  return (
    <div className="grid content-start gap-1 bg-background p-4">
      <dt className="text-sm text-muted-foreground">{label}</dt>
      <dd className="text-2xl font-semibold">{value}</dd>
      {note ? <dd className="text-xs text-muted-foreground">{note}</dd> : null}
    </div>
  );
}
