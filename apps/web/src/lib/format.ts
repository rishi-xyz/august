/**
 * Date, duration and cost formatting for the dashboard, in one place (R2). Formatting
 * runs on the server for server components, so dates are shown in UTC with
 * the zone named, rather than in a time zone the server happens to have.
 */

const dateFormat = new Intl.DateTimeFormat("en", { dateStyle: "medium", timeZone: "UTC" });
const dayFormat = new Intl.DateTimeFormat("en", {
  month: "short",
  day: "numeric",
  timeZone: "UTC",
});
const percentFormat = new Intl.NumberFormat("en", { style: "percent", maximumFractionDigits: 0 });
const dateTimeFormat = new Intl.DateTimeFormat("en", {
  year: "numeric",
  month: "short",
  day: "numeric",
  hour: "numeric",
  minute: "2-digit",
  timeZone: "UTC",
  timeZoneName: "short",
});

/** "Dec 17, 2026". */
export function formatDate(iso: string): string {
  return dateFormat.format(new Date(iso));
}

/** "Dec 17", for places that make the year clear. */
export function formatDay(iso: string): string {
  return dayFormat.format(new Date(iso));
}

/** A share as "83%". */
export function formatPercent(share: number): string {
  return percentFormat.format(share);
}

/** "Dec 17, 2026, 3:04 PM UTC". */
export function formatDateTime(iso: string): string {
  return dateTimeFormat.format(new Date(iso));
}

/** "just now", "5 min ago", "3 h ago", "2 days ago"; the date once a week has passed. */
export function formatAgo(iso: string, now: number): string {
  const minutes = Math.floor((now - Date.parse(iso)) / 60_000);
  if (minutes < 1) {
    return "just now";
  }
  if (minutes < 60) {
    return `${String(minutes)} min ago`;
  }
  const hours = Math.floor(minutes / 60);
  if (hours < 24) {
    return `${String(hours)} h ago`;
  }
  const days = Math.floor(hours / 24);
  return days < 7 ? `${String(days)} day${days === 1 ? "" : "s"} ago` : formatDate(iso);
}

/** "850 ms", "12 s", "3 min 5 s", "1 h 4 min". */
export function formatDuration(ms: number): string {
  if (ms < 1000) {
    return `${String(Math.max(0, Math.round(ms)))} ms`;
  }
  const seconds = Math.floor(ms / 1000);
  if (seconds < 60) {
    return `${String(seconds)} s`;
  }
  const [big, small, bigUnit, smallUnit] =
    seconds < 3600
      ? [Math.floor(seconds / 60), seconds % 60, "min", "s"]
      : [Math.floor(seconds / 3600), Math.floor((seconds % 3600) / 60), "h", "min"];
  return `${String(big)} ${bigUnit}` + (small > 0 ? ` ${String(small)} ${smallUnit}` : "");
}

/** A decimal dollar amount from the API: "$0.41", or "<$0.01" when it would round to nothing. */
export function formatCost(usd: string): string {
  const amount = Number(usd);
  return amount > 0 && amount < 0.01 ? "<$0.01" : `$${amount.toFixed(2)}`;
}
