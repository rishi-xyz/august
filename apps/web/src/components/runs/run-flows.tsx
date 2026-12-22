import type { RunFlow } from "@august/shared";

import { Badge, type Tone } from "@/components/ui/badge";
import { Table, Td, Th } from "@/components/ui/table";
import { formatDuration } from "@/lib/format";

const statuses: Record<RunFlow["status"], { label: string; tone: Tone }> = {
  pending: { label: "Waiting", tone: "queued" },
  running: { label: "Running", tone: "running" },
  passed: { label: "Passed", tone: "passed" },
  failed: { label: "Failed", tone: "failed" },
  skipped: { label: "Skipped", tone: "canceled" },
};

const modes: Record<RunFlow["mode"], string> = {
  replay: "Replayed",
  heal: "Healed",
  explore: "Explored",
};

/** The flows a run played, in order. */
export function RunFlows({ flows }: { flows: RunFlow[] }) {
  return (
    <Table caption="Flows played in the run">
      <thead>
        <tr>
          <Th>Flow</Th>
          <Th>Result</Th>
          <Th>How</Th>
          <Th className="text-right">Steps</Th>
          <Th className="text-right">Time</Th>
        </tr>
      </thead>
      <tbody>
        {flows.map((flow) => {
          const { label, tone } = statuses[flow.status];
          return (
            <tr key={flow.id}>
              <Td>
                <span className="font-medium">{flow.flow_name}</span>{" "}
                <span className="text-xs text-muted-foreground">v{flow.flow_version}</span>
              </Td>
              <Td>
                <Badge tone={tone}>{label}</Badge>
              </Td>
              <Td>{modes[flow.mode]}</Td>
              <Td className="text-right whitespace-nowrap tabular-nums">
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
