import { focusRing } from "./styles";

/** Props of {@link SkipLink}. */
export interface SkipLinkProps {
  /** Id of the element to jump to (the `main` landmark). */
  target: string;
}

/** "Skip to content": the first focusable element of every layout (WCAG 2.4.1). */
export function SkipLink({ target }: SkipLinkProps) {
  return (
    <a
      href={`#${target}`}
      className={`sr-only rounded-md border border-border bg-background shadow-md focus:not-sr-only focus:absolute focus:top-3 focus:left-3 focus:z-50 focus:px-4 focus:py-2 ${focusRing}`}
    >
      Skip to content
    </a>
  );
}
