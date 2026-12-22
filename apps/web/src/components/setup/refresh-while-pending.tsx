"use client";

import { useRouter } from "next/navigation";
import { useEffect } from "react";

const everyMs = 2000;

/** Re-reads the page's server data every two seconds while it is mounted and the tab is visible. */
export function RefreshWhilePending() {
  const router = useRouter();
  useEffect(() => {
    const timer = setInterval(() => {
      if (document.visibilityState === "visible") {
        router.refresh();
      }
    }, everyMs);
    return () => {
      clearInterval(timer);
    };
  }, [router]);
  return null;
}
