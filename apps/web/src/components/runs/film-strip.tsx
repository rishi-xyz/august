"use client";

import type { StepResult } from "@august/shared";
import Link from "next/link";

import { focusRing } from "@/components/ui/styles";
import { useCenteredInRow } from "@/components/ui/use-centered-in-row";
import { stepText } from "@/lib/steps";

import { ArtifactImage } from "./artifact-image";
import { outcomeLook } from "./outcome-look";

/** How many frames a strip shows; a flow's last steps are where it ended or broke. */
const maxFrames = 5;

/** Props of {@link FilmStrip}. */
export interface FilmStripProps {
  /** The org's slug, for artifact links. */
  org: string;
  /** The flow's own page; a frame opens it on its step. */
  flowHref: string;
  steps: StepResult[];
}

/**
 * A flow's last steps as a strip of screenshots, the failed one marked: what
 * happened, seen before anything is read. Each frame opens the flow at its step.
 */
export function FilmStrip({ org, flowHref, steps }: FilmStripProps) {
  const row = useCenteredInRow<HTMLOListElement>("[data-failed]", flowHref);
  const from = Math.max(0, steps.length - maxFrames);
  return (
    <ol
      ref={row}
      aria-label={
        from === 0 ? "Steps" : `The last ${String(maxFrames)} of ${String(steps.length)} steps`
      }
      start={from + 1}
      className="-m-1 grid scroll-row auto-cols-[minmax(10rem,18rem)] grid-flow-col gap-3 p-1"
    >
      {steps.slice(from).map((step, i) => {
        const at = from + i + 1;
        const failed = step.status === "failed";
        const { label, Icon } = outcomeLook[step.status];
        return (
          <li key={at} data-failed={failed || undefined}>
            <Link
              href={`${flowHref}?step=${String(at)}`}
              className={`group grid gap-2 rounded-md ${focusRing}`}
            >
              <span
                className={`relative block aspect-16/10 overflow-hidden rounded-md bg-muted outline ${
                  failed
                    ? "outline-3 outline-status-failed"
                    : "outline-border group-hover:outline-foreground/40"
                }`}
              >
                {step.screenshot ? (
                  <ArtifactImage
                    org={org}
                    id={step.screenshot}
                    alt=""
                    loading="lazy"
                    className="size-full object-cover object-top"
                  />
                ) : (
                  <span className="flex size-full items-center justify-center text-xs text-muted-foreground">
                    No screenshot
                  </span>
                )}
                {failed ? (
                  <span className="absolute inset-x-0 bottom-0 flex items-center gap-1 bg-status-failed px-2 py-1 text-xs font-medium text-white">
                    <Icon className="size-3.5" />
                    {label} here
                  </span>
                ) : null}
              </span>
              <span className="flex gap-2 text-xs leading-4">
                <span aria-hidden="true" className="text-muted-foreground tabular-nums">
                  {at}
                </span>
                <span className="line-clamp-2 wrap-anywhere group-hover:underline">
                  {stepText(step)}
                </span>
              </span>
            </Link>
          </li>
        );
      })}
    </ol>
  );
}
