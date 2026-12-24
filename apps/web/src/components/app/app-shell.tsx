import type { Me, Org } from "@august/shared";
import type { ReactNode } from "react";

import { SkipLink } from "@/components/ui/skip-link";
import { Wordmark } from "@/components/ui/wordmark";
import { appHomePath } from "@/config/routes";

import { OrgNav } from "./org-nav";
import { OrgSwitcher } from "./org-switcher";
import { SessionProvider } from "./session";
import { UserMenu } from "./user-menu";

/** Id of the dashboard's main landmark, the skip link's target. */
export const appMainId = "main";

/** Props of {@link AppShell}. */
export interface AppShellProps {
  me: Me;
  /** The current org; without one (e.g. creating the first org) there is no sidebar. */
  org?: Org;
  children: ReactNode;
}

/**
 * The signed-in frame of every dashboard page: top bar (wordmark, org
 * switcher, user menu), the org's sidebar and the main landmark. It also
 * provides the session to client components ({@link SessionProvider}).
 */
export function AppShell({ me, org, children }: AppShellProps) {
  return (
    <SessionProvider
      value={{ user: me.user, orgs: me.orgs, csrfToken: me.csrf_token }}
      {...(org ? { org } : {})}
    >
      <div className="flex min-h-full flex-1 flex-col">
        <SkipLink target={appMainId} />
        <header className="sticky top-0 z-30 flex h-14 items-center gap-2 border-b border-border bg-background/90 px-3 backdrop-blur md:px-4">
          <Wordmark href={appHomePath} />
          {org ? (
            <>
              <span aria-hidden="true" className="text-border">
                /
              </span>
              <OrgSwitcher current={org} orgs={me.orgs} />
            </>
          ) : null}
          <div className="ml-auto">
            <UserMenu user={me.user} org={org} />
          </div>
        </header>
        <div className="flex flex-1 flex-col md:flex-row">
          {org ? (
            <aside className="border-b border-border md:sticky md:top-14 md:h-[calc(100dvh-3.5rem)] md:w-52 md:shrink-0 md:border-r md:border-b-0">
              <OrgNav />
            </aside>
          ) : null}
          <main
            id={appMainId}
            tabIndex={-1}
            className="min-w-0 flex-1 bg-canvas px-4 py-6 focus:outline-none md:px-8 md:py-8"
          >
            <div className="mx-auto grid max-w-6xl grid-cols-1 gap-6">{children}</div>
          </main>
        </div>
      </div>
    </SessionProvider>
  );
}

/** The shell's loading state: the same frame with placeholder blocks, so nothing jumps. */
export function AppShellSkeleton() {
  return (
    <div className="flex min-h-full flex-1 flex-col" aria-busy="true">
      <div className="h-14 border-b border-border" />
      <div className="flex flex-1 flex-col md:flex-row">
        <div className="h-16 border-b border-border md:h-auto md:w-52 md:border-r md:border-b-0" />
        <div className="flex-1 bg-canvas px-4 py-6 md:px-8 md:py-8">
          <span className="sr-only">Loading…</span>
        </div>
      </div>
    </div>
  );
}
