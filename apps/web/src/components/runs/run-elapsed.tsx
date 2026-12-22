"use client";

import type { Run } from "@august/shared";

import { formatDuration } from "@/lib/format";
import { isLive, runDuration } from "@/lib/runs";

import { useNow } from "./use-now";

/** How long a run took, counting up while it is going; a dash before it starts. */
export function RunElapsed({ run, now }: { run: Run; now: number }) {
  const duration = runDuration(run, useNow(now, isLive(run)));
  return (
    <span className="whitespace-nowrap tabular-nums">
      {duration === undefined ? "–" : formatDuration(duration)}
    </span>
  );
}
