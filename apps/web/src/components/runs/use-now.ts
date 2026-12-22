"use client";

import { useEffect, useState } from "react";

/**
 * The server's time, moving on every second while `live`. It starts at
 * `serverTime` (when the page's data was read) and follows the browser's
 * clock from there, so a wrong clock on the visitor's machine doesn't matter.
 */
export function useNow(serverTime: number, live: boolean): number {
  const [now, setNow] = useState(serverTime);
  useEffect(() => {
    if (!live) {
      return;
    }
    const mounted = performance.now();
    const timer = setInterval(() => {
      setNow(serverTime + performance.now() - mounted);
    }, 1000);
    return () => {
      clearInterval(timer);
    };
  }, [serverTime, live]);
  return live ? Math.max(now, serverTime) : serverTime;
}
