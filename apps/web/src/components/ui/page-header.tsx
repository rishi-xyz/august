import Link from "next/link";
import type { ReactNode } from "react";

import { ChevronDownIcon } from "./icons";
import { focusRing } from "./styles";

/** Props of {@link PageHeader}. */
export interface PageHeaderProps {
  /** The page's `h1`. */
  title: string;
  /** The page this one belongs to, linked above the title. */
  back?: { href: string; label: string };
  /** A mark before the title, such as a run's status icon. */
  icon?: ReactNode;
  description?: ReactNode;
  /** Page-level actions, right-aligned on wide screens. */
  actions?: ReactNode;
}

/** The title block every dashboard page starts with: the way back, one `h1`, a description and actions. */
export function PageHeader({ title, back, icon, description, actions }: PageHeaderProps) {
  return (
    <div className="flex flex-col gap-4 sm:flex-row sm:items-start sm:justify-between">
      <div className="grid min-w-0 gap-1">
        {back ? (
          <Link
            href={back.href}
            className={`-ml-1 flex w-fit items-center gap-1 rounded-sm pr-1 text-sm text-muted-foreground hover:text-foreground ${focusRing}`}
          >
            <ChevronDownIcon className="size-4 rotate-90" />
            {back.label}
          </Link>
        ) : null}
        <h1 className="flex items-start gap-2 text-2xl font-semibold tracking-tight">
          {icon ? <span className="flex h-lh shrink-0 items-center">{icon}</span> : null}
          <span className="min-w-0 text-balance wrap-anywhere">{title}</span>
        </h1>
        {description ? (
          <div className="max-w-3xl text-sm text-muted-foreground">{description}</div>
        ) : null}
      </div>
      {actions ? <div className="flex shrink-0 flex-wrap gap-2">{actions}</div> : null}
    </div>
  );
}

/** Props of {@link Panel}. */
export interface PanelProps {
  /** The section's `h2`; also its accessible name. */
  title: string;
  description?: ReactNode;
  actions?: ReactNode;
  children: ReactNode;
}

/**
 * A titled card section of a page (a settings group, a list). Tables and row
 * lists inside it run to its edges ({@link flushInPanel}), so a panel never holds a second box.
 */
export function Panel({ title, description, actions, children }: PanelProps) {
  const id = `panel-${title.toLowerCase().replace(/[^a-z0-9]+/g, "-")}`;
  return (
    <section
      aria-labelledby={id}
      data-panel=""
      className="grid grid-cols-1 gap-4 rounded-lg border border-border bg-background p-4 sm:p-5"
    >
      <div className="flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between">
        <div className="grid gap-1">
          <h2 id={id} className="text-base font-semibold">
            {title}
          </h2>
          {description ? (
            <p className="max-w-3xl text-sm text-muted-foreground">{description}</p>
          ) : null}
        </div>
        {actions ? <div className="shrink-0">{actions}</div> : null}
      </div>
      {children}
    </section>
  );
}
