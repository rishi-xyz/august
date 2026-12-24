"use client";

import type { StepResult } from "@august/shared";
import { useRef, useState } from "react";

import { toneClassName } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { focusRing } from "@/components/ui/styles";
import { artifactHref } from "@/lib/api/artifacts";
import { formatDuration } from "@/lib/format";
import { stepText, targetText } from "@/lib/steps";

import { ArtifactImage } from "./artifact-image";
import { outcomeLook } from "./outcome-look";
import { StepError } from "./step-error";

/** Props of {@link FlowPlayer}. */
export interface FlowPlayerProps {
  /** The org's slug, for artifact links. */
  org: string;
  steps: StepResult[];
  /** The video artifact's ID, if the flow has one. */
  video?: string | undefined;
  /** The step to open, from 1; otherwise the one that failed, or the last. */
  open?: number | undefined;
}

/** The step to open first: the one that failed, or the last. */
export function firstStep(steps: StepResult[]): number {
  const failed = steps.findIndex((step) => step.status === "failed");
  return failed >= 0 ? failed : Math.max(0, steps.length - 1);
}

/** Roughly when a step begins in the video, in seconds: after the steps before it. */
export function stepStart(steps: StepResult[], index: number): number {
  return steps.slice(0, index).reduce((sum, step) => sum + step.duration_ms, 0) / 1000;
}

/** A flow's steps in words beside the selected step's screenshot, or the video moved to that step. */
export function FlowPlayer({ org, steps, video, open }: FlowPlayerProps) {
  const [selected, setSelected] = useState(() =>
    open !== undefined && steps[open - 1] ? open - 1 : firstStep(steps),
  );
  const [showVideo, setShowVideo] = useState(false);
  const player = useRef<HTMLVideoElement>(null);
  const step = steps[selected];
  const seek = (index: number) => {
    if (player.current) {
      player.current.currentTime = stepStart(steps, index);
    }
  };
  return (
    <div className="grid grid-cols-1 gap-6 lg:grid-cols-[minmax(0,1fr)_minmax(0,2fr)]">
      <ol aria-label="Steps" className="-mx-2 grid content-start">
        {steps.map((s, i) => {
          const { label, tone, Icon } = outcomeLook[s.status];
          return (
            <li key={i}>
              <button
                type="button"
                aria-current={i === selected ? "step" : undefined}
                onClick={() => {
                  setSelected(i);
                  seek(i);
                }}
                className={`flex w-full items-start gap-2 rounded-md px-2 py-2 text-left text-sm ${focusRing} ${
                  i === selected ? "bg-muted font-medium" : "hover:bg-muted/60"
                }`}
              >
                <Icon className={`mt-0.5 size-4 shrink-0 ${toneClassName[tone].icon}`} />
                <span className="sr-only">{label}:</span>
                <span className="grid min-w-0 flex-1 gap-1">
                  <span className="wrap-anywhere">{stepText(s)}</span>
                  {s.healed_from ? (
                    <span className="text-xs font-normal text-muted-foreground">
                      Healed: it used to find {targetText(s.healed_from)}
                    </span>
                  ) : null}
                </span>
                <span className="text-xs leading-5 font-normal whitespace-nowrap text-muted-foreground tabular-nums">
                  {formatDuration(s.duration_ms)}
                </span>
              </button>
            </li>
          );
        })}
      </ol>
      <div className="grid grid-cols-1 content-start gap-3 lg:sticky lg:top-20 lg:self-start">
        {video ? (
          <div role="group" aria-label="Show" className="flex gap-2">
            {[false, true].map((asVideo) => (
              <Button
                key={String(asVideo)}
                size="sm"
                variant={showVideo === asVideo ? "secondary" : "ghost"}
                aria-pressed={showVideo === asVideo}
                onClick={() => {
                  setShowVideo(asVideo);
                }}
              >
                {asVideo ? "Video" : "Screenshot"}
              </Button>
            ))}
          </div>
        ) : null}
        {step?.error ? (
          <StepError
            key={selected}
            step={{ ...step, error: step.error }}
            at={selected + 1}
            of={steps.length}
          />
        ) : null}
        {showVideo && video ? (
          <video
            ref={player}
            controls
            muted
            playsInline
            src={artifactHref(org, video)}
            aria-label="Video of the flow"
            onLoadedMetadata={() => {
              seek(selected);
            }}
            className="w-full rounded-lg border border-border bg-muted"
          />
        ) : step?.screenshot ? (
          <ArtifactImage
            org={org}
            id={step.screenshot}
            alt={`The page after step ${String(selected + 1)}`}
            className="w-full rounded-lg border border-border bg-muted"
          />
        ) : (
          <p className="rounded-lg border border-dashed border-border px-6 py-12 text-center text-sm text-muted-foreground">
            {steps.length === 0 ? "This flow recorded no steps." : "This step has no screenshot."}
          </p>
        )}
        {step && step.code !== stepText(step) ? (
          <pre
            aria-label="The step as Playwright code"
            className="font-mono text-xs leading-5 wrap-anywhere whitespace-pre-wrap text-muted-foreground"
          >
            {step.code}
          </pre>
        ) : null}
      </div>
    </div>
  );
}
