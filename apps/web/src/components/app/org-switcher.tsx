import type { Org } from "@august/shared";
import Link from "next/link";

import { Badge } from "@/components/ui/badge";
import { CheckIcon, ChevronDownIcon, PlusIcon } from "@/components/ui/icons";
import { PopoverPanel, popoverItemClassName } from "@/components/ui/popover-panel";
import { newOrgPath, orgPath } from "@/config/routes";
import { roleLabels } from "@/lib/rbac";

/** Props of {@link OrgSwitcher}. */
export interface OrgSwitcherProps {
  current: Org;
  orgs: Org[];
}

/** The current org's name, opening a list of the user's other orgs and "Create org". */
export function OrgSwitcher({ current, orgs }: OrgSwitcherProps) {
  return (
    <PopoverPanel
      id="org-switcher"
      triggerLabel={`Switch org (current: ${current.name})`}
      triggerClassName="min-w-0 px-2 py-1.5"
      trigger={
        <>
          <span className="truncate text-sm font-medium">{current.name}</span>
          <ChevronDownIcon className="size-4 shrink-0 text-muted-foreground" />
        </>
      }
    >
      <p className="px-3 pt-2 pb-1 text-xs font-medium text-muted-foreground">Your orgs</p>
      <ul>
        {orgs.map((org) => (
          <li key={org.id}>
            <Link
              href={orgPath(org.slug)}
              aria-current={org.id === current.id ? "page" : undefined}
              className={popoverItemClassName}
            >
              <span className="min-w-0 flex-1 truncate">{org.name}</span>
              <Badge>{roleLabels[org.role]}</Badge>
              {org.id === current.id ? <CheckIcon className="size-4 text-primary" /> : null}
            </Link>
          </li>
        ))}
      </ul>
      <div className="my-1 border-t border-border" />
      <Link href={newOrgPath} className={popoverItemClassName}>
        <PlusIcon className="size-4" />
        Create org
      </Link>
    </PopoverPanel>
  );
}
