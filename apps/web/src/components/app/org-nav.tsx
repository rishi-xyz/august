"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";

import { focusRing } from "@/components/ui/styles";
import { orgNav } from "@/config/nav";
import { orgPath } from "@/config/routes";
import { can } from "@/lib/rbac";

import { useOrg } from "./session";

/** Whether `pathname` is `href` or below it. */
export function isActivePath(pathname: string, href: string): boolean {
  return pathname === href || pathname.startsWith(`${href}/`);
}

/** The org's sidebar: a vertical list on wide screens; on narrow ones a row that fits every entry. */
export function OrgNav() {
  const org = useOrg();
  const pathname = usePathname();
  const items = orgNav.filter((item) => !item.capability || can(org, item.capability));
  return (
    <nav aria-label="Org">
      <ul className="grid auto-cols-fr grid-flow-col gap-1 px-1 py-1 md:flex md:flex-col md:px-3 md:py-4">
        {items.map(({ label, segment, icon: Icon }) => {
          const href = orgPath(org.slug, segment);
          const active = isActivePath(pathname, href);
          return (
            <li key={segment}>
              <Link
                href={href}
                aria-current={active ? "page" : undefined}
                className={`flex flex-col items-center gap-1 rounded-md py-2 text-xs whitespace-nowrap md:flex-row md:gap-2 md:px-3 md:text-sm ${focusRing} ${
                  active
                    ? "bg-muted font-medium text-foreground"
                    : "text-muted-foreground hover:bg-muted hover:text-foreground"
                }`}
              >
                <Icon className="size-4" />
                {label}
              </Link>
            </li>
          );
        })}
      </ul>
    </nav>
  );
}
