import type { Org, User } from "@august/shared";
import Link from "next/link";

import { PopoverPanel, popoverItemClassName } from "@/components/ui/popover-panel";
import { orgPath } from "@/config/routes";

import { SignOutButton } from "./sign-out-button";

/** Props of {@link UserMenu}. */
export interface UserMenuProps {
  user: User;
  /** The current org, for links to its settings; absent outside `/[org]`. */
  org?: Org | undefined;
}

/** Up to two initials for the avatar fallback. */
export function initials(user: Pick<User, "name" | "email">): string {
  const source = user.name.trim() || user.email;
  const parts = source.split(/[\s@._-]+/).filter(Boolean);
  return parts
    .slice(0, 2)
    .map((p) => p.charAt(0).toUpperCase())
    .join("");
}

/** The avatar in the top bar, opening the user's name, account links and "Sign out". */
export function UserMenu({ user, org }: UserMenuProps) {
  return (
    <PopoverPanel
      id="user-menu"
      triggerLabel={`Account: ${user.name || user.email}`}
      triggerClassName="p-1"
      trigger={
        <span
          aria-hidden="true"
          className="flex size-8 items-center justify-center rounded-full bg-primary/15 text-xs font-semibold text-primary"
        >
          {initials(user)}
        </span>
      }
    >
      <div className="px-3 py-2">
        <p className="truncate text-sm font-medium">{user.name || user.email}</p>
        {user.name ? <p className="truncate text-xs text-muted-foreground">{user.email}</p> : null}
      </div>
      <div className="my-1 border-t border-border" />
      {org ? (
        <Link href={orgPath(org.slug, "settings", "sessions")} className={popoverItemClassName}>
          Sessions
        </Link>
      ) : null}
      <SignOutButton className={popoverItemClassName} />
    </PopoverPanel>
  );
}
