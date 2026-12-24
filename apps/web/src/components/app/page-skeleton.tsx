import { Skeleton } from "@/components/ui/states";

/** The default loading state of a dashboard page: a title, a line of text and a block of rows. */
export function PageSkeleton() {
  return (
    <div aria-busy="true" className="grid gap-6">
      <span className="sr-only">Loading…</span>
      <div className="grid gap-2">
        <Skeleton className="h-7 w-48" />
        <Skeleton className="h-4 w-80 max-w-full" />
      </div>
      <div className="grid gap-2 rounded-lg border border-border bg-background p-4">
        {[0, 1, 2, 3, 4].map((row) => (
          <Skeleton key={row} className="h-8 w-full" />
        ))}
      </div>
    </div>
  );
}

/** The loading state of one panel (a settings tab, a list): a heading and a few rows. */
export function PanelSkeleton() {
  return (
    <div aria-busy="true" className="grid gap-3 rounded-lg border border-border bg-background p-6">
      <span className="sr-only">Loading…</span>
      <Skeleton className="h-5 w-40" />
      <Skeleton className="h-10 w-full" />
      <Skeleton className="h-10 w-full" />
    </div>
  );
}
