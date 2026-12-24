"use client";

import { useEffect, useRef, type RefObject } from "react";

/**
 * For a row that scrolls sideways: brings the child matching `selector` into
 * view when the row appears and whenever `on` changes. Only the row scrolls, never the page.
 */
export function useCenteredInRow<T extends HTMLElement>(
  selector: string,
  on: string,
): RefObject<T | null> {
  const row = useRef<T>(null);
  useEffect(() => {
    const item = row.current?.querySelector<HTMLElement>(selector);
    if (row.current && item) {
      const box = row.current.getBoundingClientRect();
      const at = item.getBoundingClientRect();
      row.current.scrollLeft += at.left - box.left - (box.width - at.width) / 2;
    }
  }, [selector, on]);
  return row;
}
