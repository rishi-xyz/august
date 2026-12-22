"use client";

import { useRouter } from "next/navigation";
import { useEffect } from "react";

import { useOrg } from "@/components/app/session";
import { followRun } from "@/lib/run-events";

/** Re-reads the page's server data whenever the run changes. Render it only while the run is going. */
export function LiveRun({ runId }: { runId: string }) {
  const router = useRouter();
  const { slug } = useOrg();
  useEffect(
    () =>
      followRun(slug, runId, () => {
        router.refresh();
      }),
    [router, slug, runId],
  );
  return null;
}
