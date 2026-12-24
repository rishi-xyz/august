"use client";

import { useNow } from "@/components/runs/use-now";
import { formatAgo, formatDateTime } from "@/lib/format";

/** How often the text catches up with the clock. */
const everyMs = 30_000;

/** Props of {@link TimeAgo}. */
export interface TimeAgoProps {
  iso: string;
  /** The server's time when the page was read. */
  now: number;
}

/** A moment as its distance from now, "5 min ago", with the exact time on hover. */
export function TimeAgo({ iso, now }: TimeAgoProps) {
  return (
    <time dateTime={iso} title={formatDateTime(iso)} className="whitespace-nowrap">
      {formatAgo(iso, useNow(now, true, everyMs))}
    </time>
  );
}
