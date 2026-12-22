"use client";

import type { StepResult, Target } from "@august/shared";
import { useRef, useState } from "react";

import { toneClassName } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { focusRing } from "@/components/ui/styles";
import { artifactHref } from "@/lib/api/artifacts";
import { formatDuration } from "@/lib/format";

import { outcomeLook } from "./outcome-look";

/** Props of {@link FlowPlayer}. */
export interface FlowPlayerProps {
  /** The org's slug, for artifact links. */
  org: string;
  steps: StepResult[];
  /** The video artifact's ID, if the flow has one. */
  video?: string | undefined;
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

function targetText({ kind, value, name }: Target): string {
  return `${kind.replaceAll("_", " ")} “${value}”${name === undefined ? "" : ` named “${name}”`}`;
}

/** A flow's steps beside the selected step's screenshot, or the video moved to that step. */
export function FlowPlayer({ org, steps, video }: FlowPlayerProps) {
  const [selected, setSelected] = useState(() => firstStep(steps));
  const [showVideo, setShowVideo] = useState(false);
  const player = useRef<HTMLVideoElement>(null);
  const step = steps[selected];
  const seek = (index: number) => {
    if (player.current) {
      player.current.currentTime = stepStart(steps, index);
    }
  };
  return (
    <div className="grid gap-6 lg:grid-cols-[minmax(0,2fr)_minmax(0,3fr)]">
      <ol aria-label="Steps" className="grid content-start gap-1">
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
                className={`flex w-full items-start gap-2 rounded-md border px-3 py-2 text-left text-sm ${focusRing} ${
                  i === selected
                    ? "border-primary bg-primary/5"
                    : "border-transparent hover:bg-muted"
                }`}
              >
                <Icon className={`mt-0.5 size-4 shrink-0 ${toneClassName[tone].icon}`} />
                <span className="sr-only">{label}:</span>
                <span className="grid min-w-0 flex-1 gap-1">
                  <span className="font-mono text-xs leading-5 wrap-anywhere">{s.code}</span>
                  {s.healed_from ? (
                    <span className="text-xs text-muted-foreground">
                      Healed: it used to find the {targetText(s.healed_from)}
                    </span>
                  ) : null}
                </span>
                <span className="text-xs leading-5 whitespace-nowrap text-muted-foreground tabular-nums">
                  {formatDuration(s.duration_ms)}
                </span>
              </button>
            </li>
          );
        })}
      </ol>
      <div className="grid content-start gap-3">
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
          <p
            role="note"
            className="rounded-md border border-status-failed/40 bg-status-failed/10 p-3 font-mono text-xs wrap-anywhere whitespace-pre-wrap"
          >
            {step.error}
          </p>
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
          // A redirect to a short-lived storage URL, which next/image can't optimise.
          // eslint-disable-next-line @next/next/no-img-element
          <img
            src={artifactHref(org, step.screenshot)}
            alt={`The page after step ${String(selected + 1)}`}
            className="w-full rounded-lg border border-border bg-muted"
          />
        ) : (
          <p className="rounded-lg border border-dashed border-border px-6 py-12 text-center text-sm text-muted-foreground">
            {steps.length === 0 ? "This flow recorded no steps." : "This step has no screenshot."}
          </p>
        )}
      </div>
    </div>
  );
}
