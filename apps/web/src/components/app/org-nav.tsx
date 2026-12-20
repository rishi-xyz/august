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

/** The org's sidebar: a vertical list on wide screens, a scrolling row on narrow ones. */
export function OrgNav() {
  const org = useOrg();
  const pathname = usePathname();
  const items = orgNav.filter((item) => !item.capability || can(org, item.capability));
  return (
    <nav aria-label="Org">
      <ul className="flex gap-1 overflow-x-auto px-2 py-2 md:flex-col md:overflow-visible md:px-3 md:py-4">
        {items.map(({ label, segment, icon: Icon }) => {
          const href = orgPath(org.slug, segment);
          const active = isActivePath(pathname, href);
          return (
            <li key={segment}>
              <Link
                href={href}
                aria-current={active ? "page" : undefined}
                className={`flex items-center gap-2 rounded-md px-3 py-2 text-sm whitespace-nowrap ${focusRing} ${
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
