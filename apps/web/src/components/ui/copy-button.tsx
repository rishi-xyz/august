"use client";

import { useEffect, useState } from "react";

import { Button } from "./button";

/** How long the button confirms or reports a failed copy. */
const feedbackMs = 2500;

/** Props of {@link CopyButton}. */
export interface CopyButtonProps {
  /** What lands on the clipboard. */
  text: string;
  label: string;
}

/** Copies text to the clipboard and says whether it worked. */
export function CopyButton({ text, label }: CopyButtonProps) {
  const [result, setResult] = useState<"copied" | "failed" | null>(null);
  useEffect(() => {
    if (!result) {
      return;
    }
    const timer = setTimeout(() => {
      setResult(null);
    }, feedbackMs);
    return () => {
      clearTimeout(timer);
    };
  }, [result]);
  return (
    <>
      <Button
        variant="secondary"
        size="sm"
        onClick={() => {
          navigator.clipboard.writeText(text).then(
            () => {
              setResult("copied");
            },
            () => {
              setResult("failed");
            },
          );
        }}
      >
        {result === "copied" ? "Copied" : label}
      </Button>
      <span role="status" className={result === "failed" ? "self-center text-sm" : "sr-only"}>
        {result === "copied" ? "Copied to the clipboard" : null}
        {result === "failed" ? "Copying didn't work. Select the text instead." : null}
      </span>
    </>
  );
}
