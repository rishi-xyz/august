import type { Metadata } from "next";

import { ButtonLink } from "@/components/ui/button-link";
import { Wordmark } from "@/components/ui/wordmark";
import { appHomePath } from "@/config/routes";

/** Page title. */
export const metadata: Metadata = { title: "Not found" };

/**
 * Any unknown URL, including an org the visitor doesn't belong to: the API
 * answers 404 for both, so the dashboard never confirms an org exists.
 */
export default function NotFound() {
  return (
    <main className="flex flex-1 flex-col items-center justify-center gap-6 px-6 py-24 text-center">
      <Wordmark />
      <h1 className="text-2xl font-semibold tracking-tight">Page not found</h1>
      <p className="max-w-md text-sm text-muted-foreground">
        This page doesn&apos;t exist, or you don&apos;t have access to it. If someone sent you a
        link to an org, ask them to invite you.
      </p>
      <ButtonLink href={appHomePath} variant="secondary">
        Go to your dashboard
      </ButtonLink>
    </main>
  );
}
