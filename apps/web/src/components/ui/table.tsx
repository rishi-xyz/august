import type { ReactNode, TdHTMLAttributes, ThHTMLAttributes } from "react";

/** Props of {@link Table}. */
export interface TableProps {
  /** Visible or screen-reader caption naming the table. */
  caption: string;
  /** Shows the caption on screen; off by default because a heading usually names it already. */
  showCaption?: boolean;
  children: ReactNode;
}

/** A data table that scrolls sideways on narrow screens instead of breaking the layout. */
export function Table({ caption, showCaption = false, children }: TableProps) {
  return (
    <div className="overflow-x-auto rounded-lg border border-border">
      <table className="w-full border-collapse text-left text-sm">
        <caption className={showCaption ? "p-3 text-left font-medium" : "sr-only"}>
          {caption}
        </caption>
        {children}
      </table>
    </div>
  );
}

/** A header cell; `scope="col"` by default. */
export function Th({
  className = "",
  scope = "col",
  ...props
}: ThHTMLAttributes<HTMLTableCellElement>) {
  return (
    <th
      scope={scope}
      className={`border-b border-border bg-muted px-3 py-2 text-xs font-medium tracking-wide whitespace-nowrap text-muted-foreground uppercase ${className}`}
      {...props}
    />
  );
}

/** A body cell. */
export function Td({ className = "", ...props }: TdHTMLAttributes<HTMLTableCellElement>) {
  return (
    <td className={`border-b border-border px-3 py-2.5 align-middle ${className}`} {...props} />
  );
}
