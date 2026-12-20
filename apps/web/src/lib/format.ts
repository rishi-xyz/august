/**
 * Date and time formatting for the dashboard, in one place (R2). Formatting
 * runs on the server for server components, so dates are shown in UTC with
 * the zone named, rather than in a time zone the server happens to have.
 */

const dateFormat = new Intl.DateTimeFormat("en", { dateStyle: "medium", timeZone: "UTC" });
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

/** "Dec 17, 2026, 3:04 PM UTC". */
export function formatDateTime(iso: string): string {
  return dateTimeFormat.format(new Date(iso));
}
