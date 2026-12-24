import type { RunFlow } from "@august/shared";
import Link from "next/link";

import { Badge } from "@/components/ui/badge";
import { focusRing } from "@/components/ui/styles";
import { Table, Td, Th } from "@/components/ui/table";
import { formatDuration } from "@/lib/format";

import { outcomeLook } from "./outcome-look";

/** How a flow was played. */
export const flowModes: Record<RunFlow["mode"], string> = {
  replay: "Replayed",
  heal: "Replayed with healing",
  explore: "Explored",
};

/** Props of {@link RunFlows}. */
export interface RunFlowsProps {
  /** The run's page; each flow's viewer is below it. */
  runHref: string;
  flows: RunFlow[];
}

/** The flows a run played, in order; each leads to its viewer. */
export function RunFlows({ runHref, flows }: RunFlowsProps) {
  return (
    <Table caption="Flows played in the run">
      <thead>
        <tr>
          <Th>Flow</Th>
          <Th>Result</Th>
          <Th className="hidden sm:table-cell">How</Th>
          <Th className="hidden text-right sm:table-cell">Steps</Th>
          <Th className="text-right">Time</Th>
        </tr>
      </thead>
      <tbody>
        {flows.map((flow) => {
          const { label, tone } = outcomeLook[flow.status];
          return (
            <tr key={flow.id}>
              <Td>
                <Link
                  href={`${runHref}/flows/${flow.id}`}
                  className={`rounded-sm font-medium hover:underline ${focusRing}`}
                >
                  {flow.flow_name}
                </Link>{" "}
                <span className="text-xs text-muted-foreground">v{flow.flow_version}</span>
              </Td>
              <Td>
                <Badge tone={tone}>{label}</Badge>
              </Td>
              <Td className="hidden sm:table-cell">{flowModes[flow.mode]}</Td>
              <Td className="hidden text-right whitespace-nowrap tabular-nums sm:table-cell">
                {flow.steps}
                {flow.healed_steps > 0 ? (
                  <span className="text-muted-foreground"> ({flow.healed_steps} healed)</span>
                ) : null}
              </Td>
              <Td className="text-right whitespace-nowrap tabular-nums">
                {flow.duration_ms === undefined ? "–" : formatDuration(flow.duration_ms)}
              </Td>
            </tr>
          );
        })}
      </tbody>
    </Table>
  );
}
