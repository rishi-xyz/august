"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";

import { focusRing } from "@/components/ui/styles";
import { useCenteredInRow } from "@/components/ui/use-centered-in-row";
import type { NavItem } from "@/config/nav";
import { orgPath } from "@/config/routes";
import { can } from "@/lib/rbac";

import { useOrg } from "./session";

/** Props of {@link SectionTabs}. */
export interface SectionTabsProps {
  /** Accessible name of the tab bar, e.g. "Settings". */
  label: string;
  /** Path of the section below the org, e.g. "settings". */
  section: string;
  items: readonly NavItem[];
}

/** Links between the pages of one section (settings tabs), marking the current one. */
export function SectionTabs({ label, section, items }: SectionTabsProps) {
  const org = useOrg();
  const pathname = usePathname();
  // On a phone the current tab can be beyond the row's edge.
  const row = useCenteredInRow<HTMLUListElement>("[aria-current]", pathname);
  const visible = items.filter((item) => !item.capability || can(org, item.capability));
  return (
    <nav aria-label={label} className="border-b border-border">
      <ul ref={row} className="-mb-px flex scroll-row gap-4">
        {visible.map((item) => {
          const href = item.segment
            ? orgPath(org.slug, section, item.segment)
            : orgPath(org.slug, section);
          const active = pathname === href;
          return (
            <li key={item.segment}>
              <Link
                href={href}
                aria-current={active ? "page" : undefined}
                className={`block border-b-2 px-1 py-2 text-sm whitespace-nowrap ${focusRing} ${
                  active
                    ? "border-primary font-medium text-foreground"
                    : "border-transparent text-muted-foreground hover:text-foreground"
                }`}
              >
                {item.label}
              </Link>
            </li>
          );
        })}
      </ul>
    </nav>
  );
}
