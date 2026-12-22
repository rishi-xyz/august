import type { Artifact } from "@august/shared";

import { Table, Td, Th } from "@/components/ui/table";
import { readArtifact } from "@/lib/api/artifacts";
import { formatDuration } from "@/lib/format";
import { parseHar, type HarRequest } from "@/lib/har";

/** How much of a log a page shows; the rest is in the download. */
const maxLogBytes = 256 * 1024;
const maxHarBytes = 5 * 1024 * 1024;
const maxRequests = 500;

/** Props of {@link FlowLogs}. */
export interface FlowLogsProps {
  org: string;
  /** The console log ("log") or network log ("har") to show. */
  artifact: Artifact;
  /** The visitor's session, to read the artifact with. */
  session: string;
}

/** A flow's console or network log, read on the server. */
export async function FlowLogs({ org, artifact, session }: FlowLogsProps) {
  const network = artifact.kind === "har";
  const { text, truncated } = await readArtifact(
    org,
    artifact.id,
    network ? maxHarBytes : maxLogBytes,
    session,
  );
  if (network) {
    const requests = truncated ? null : parseHar(text);
    return requests ? (
      <NetworkLog requests={requests} />
    ) : (
      <Note>This network log is too large or damaged to show here. Download it instead.</Note>
    );
  }
  return <ConsoleLog text={text} truncated={truncated} />;
}

function Note({ children }: { children: string }) {
  return <p className="text-sm text-muted-foreground">{children}</p>;
}

/** What the app wrote to the browser's console, with page errors. */
export function ConsoleLog({ text, truncated }: { text: string; truncated: boolean }) {
  if (text.trim() === "") {
    return <Note>The app wrote nothing to the console.</Note>;
  }
  return (
    <>
      <pre
        aria-label="Console log"
        tabIndex={0}
        className="max-h-128 overflow-auto rounded-lg border border-border bg-background p-3 font-mono text-xs leading-5 whitespace-pre-wrap"
      >
        {text}
      </pre>
      {truncated ? (
        <Note>This is the start of a longer log. Download it to see the rest.</Note>
      ) : null}
    </>
  );
}

/** The requests the app made, in order. */
export function NetworkLog({ requests }: { requests: HarRequest[] }) {
  if (requests.length === 0) {
    return <Note>The app made no requests.</Note>;
  }
  return (
    <>
      <Table caption="Requests">
        <thead>
          <tr>
            <Th>Status</Th>
            <Th>Method</Th>
            <Th>URL</Th>
            <Th className="text-right">Time</Th>
          </tr>
        </thead>
        <tbody>
          {requests.slice(0, maxRequests).map((r, i) => (
            <tr key={i}>
              <Td
                className={`whitespace-nowrap tabular-nums ${r.status === 0 || r.status >= 400 ? "font-semibold text-status-failed" : ""}`}
              >
                {r.status === 0 ? "No response" : r.status}
              </Td>
              <Td className="font-mono text-xs">{r.method}</Td>
              <Td className="font-mono text-xs wrap-anywhere">{r.url}</Td>
              <Td className="text-right whitespace-nowrap tabular-nums">
                {formatDuration(r.time)}
              </Td>
            </tr>
          ))}
        </tbody>
      </Table>
      {requests.length > maxRequests ? (
        <Note>{`These are the first ${String(maxRequests)} of ${String(requests.length)} requests. Download the log to see them all.`}</Note>
      ) : null}
    </>
  );
}
