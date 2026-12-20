"use client";

import { useId, useRef, type ReactNode } from "react";

import { Button, type ButtonSize, type ButtonVariant } from "./button";

/** Props of {@link ConfirmDialog}. */
export interface ConfirmDialogProps {
  /** Label of the button that opens the dialog. */
  trigger: ReactNode;
  /** Accessible name of the trigger when its label is not enough ("Remove Ada"). */
  triggerLabel?: string;
  triggerVariant?: ButtonVariant;
  triggerSize?: ButtonSize;
  /** The dialog's heading: the question being asked. */
  title: string;
  /** What will happen, in a sentence or two. */
  description: ReactNode;
  /** Label of the confirming button, e.g. "Remove member". */
  confirmLabel: string;
  /** Runs when the user confirms; the dialog closes first. */
  onConfirm: () => void;
  /** Disables the trigger while a previous action runs. */
  pending?: boolean;
}

/**
 * A native modal `<dialog>` asking to confirm a destructive action. The
 * browser provides focus containment, Esc to close and focus return; the safe
 * choice (Cancel) gets initial focus.
 */
export function ConfirmDialog({
  trigger,
  triggerLabel,
  triggerVariant = "ghost",
  triggerSize = "sm",
  title,
  description,
  confirmLabel,
  onConfirm,
  pending = false,
}: ConfirmDialogProps) {
  const ref = useRef<HTMLDialogElement>(null);
  const titleId = useId();
  const descriptionId = useId();
  return (
    <>
      <Button
        variant={triggerVariant}
        size={triggerSize}
        pending={pending}
        aria-label={triggerLabel}
        onClick={() => ref.current?.showModal()}
      >
        {trigger}
      </Button>
      <dialog
        ref={ref}
        aria-labelledby={titleId}
        aria-describedby={descriptionId}
        className="m-auto w-[min(28rem,calc(100vw-2rem))] rounded-lg border border-border bg-background p-6 text-foreground shadow-xl backdrop:bg-foreground/30"
        onClose={() => {
          const confirmed = ref.current?.returnValue === "confirm";
          if (ref.current) {
            ref.current.returnValue = "";
          }
          if (confirmed) {
            onConfirm();
          }
        }}
      >
        <h1 id={titleId} className="text-lg font-semibold">
          {title}
        </h1>
        <div id={descriptionId} className="mt-2 text-sm text-muted-foreground">
          {description}
        </div>
        <form method="dialog" className="mt-6 flex justify-end gap-2">
          <Button type="submit" value="cancel" variant="secondary" size="sm" autoFocus>
            Cancel
          </Button>
          <Button type="submit" value="confirm" variant="danger" size="sm">
            {confirmLabel}
          </Button>
        </form>
      </dialog>
    </>
  );
}
