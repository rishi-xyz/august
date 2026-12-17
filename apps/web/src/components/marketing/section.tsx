import type { ReactNode } from "react";

import type { SectionCopy } from "@/content/marketing";

/** Props of {@link Section}. */
export interface SectionProps {
  /** Anchor id, heading and intro, from the content module. */
  copy: SectionCopy;
  children: ReactNode;
}

/** Shared container width and side padding for every marketing band. */
export const containerClassName = "mx-auto w-full max-w-6xl px-6";

/** A landing-page section: a labelled band with a heading, an optional intro and content. */
export function Section({ copy, children }: SectionProps) {
  const titleId = `${copy.id}-title`;
  return (
    <section id={copy.id} aria-labelledby={titleId} className="scroll-mt-16 py-16 sm:py-24">
      <div className={containerClassName}>
        <div className="max-w-2xl">
          <h2
            id={titleId}
            className="text-3xl font-semibold tracking-tight text-balance sm:text-4xl"
          >
            {copy.title}
          </h2>
          {copy.intro ? (
            <p className="mt-4 text-lg text-pretty text-muted-foreground">{copy.intro}</p>
          ) : null}
        </div>
        <div className="mt-10 sm:mt-12">{children}</div>
      </div>
    </section>
  );
}
