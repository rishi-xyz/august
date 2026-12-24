import type { ReactNode, TdHTMLAttributes, ThHTMLAttributes } from "react";

import { flushInPanel } from "./styles";

/** Outer cells line up with the text of the panel around the table. */
const edges =
  "sm:in-data-panel:first:pl-5 sm:in-data-panel:last:pr-5 in-data-panel:first:pl-4 in-data-panel:last:pr-4";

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
    // `relative` keeps visually hidden text inside the scroller; without it that text widens the page.
    <div className={`relative overflow-x-auto ${flushInPanel}`}>
      <table className="w-full border-collapse text-left text-sm [&>tbody>tr:last-child>td]:border-b-0">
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
      className={`border-b border-border px-3 py-2 text-xs font-medium whitespace-nowrap text-muted-foreground ${edges} ${className}`}
      {...props}
    />
  );
}

/** A body cell. */
export function Td({ className = "", ...props }: TdHTMLAttributes<HTMLTableCellElement>) {
  return (
    <td
      className={`border-b border-border px-3 py-2.5 align-middle ${edges} ${className}`}
      {...props}
    />
  );
}
