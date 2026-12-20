"use client";

import { useRef, type ReactNode } from "react";

import { focusRing } from "./styles";

/** Props of {@link PopoverPanel}. */
export interface PopoverPanelProps {
  /** Unique id; ties the trigger to the panel. */
  id: string;
  /** Content of the trigger button. */
  trigger: ReactNode;
  /** Accessible name of the trigger when its content is not text. */
  triggerLabel: string;
  /** Extra classes for the trigger. */
  triggerClassName?: string;
  children: ReactNode;
}

/**
 * A button that opens a light-dismiss panel of links and actions (org
 * switcher, user menu), built on the native Popover API: top layer, Esc and
 * outside click close it, focus returns to the trigger. It is navigation, not
 * an ARIA menu, so Tab moves through it. Following a link inside closes it,
 * because the layout that holds it stays mounted across navigations.
 */
export function PopoverPanel({
  id,
  trigger,
  triggerLabel,
  triggerClassName = "",
  children,
}: PopoverPanelProps) {
  const panel = useRef<HTMLDivElement>(null);
  return (
    <>
      <button
        type="button"
        popoverTarget={id}
        aria-label={triggerLabel}
        className={`flex items-center gap-2 rounded-md hover:bg-muted ${focusRing} ${triggerClassName}`}
      >
        {trigger}
      </button>
      <div
        ref={panel}
        id={id}
        popover="auto"
        className="anchored-popover w-64 rounded-lg border border-border bg-background p-1 text-foreground shadow-lg"
        onClick={(event) => {
          if (event.target instanceof Element && event.target.closest("a")) {
            panel.current?.hidePopover();
          }
        }}
      >
        {children}
      </div>
    </>
  );
}

/** Class names of a row inside a {@link PopoverPanel} (link or button). */
export const popoverItemClassName = `flex w-full items-center gap-2 rounded-md px-3 py-2 text-left text-sm hover:bg-muted ${focusRing}`;
