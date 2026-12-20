import type { Metadata } from "next";

import { AcceptInvite } from "@/components/auth/accept-invite";
import { AuthCard } from "@/components/auth/auth-card";

/** Page title. */
export const metadata: Metadata = { title: "Accept invite" };

/** Where invite emails link: joins the org once signed in with the invited address. */
export default function AcceptInvitePage() {
  return (
    <AuthCard title="Join your team on August" description="Someone invited you to an org.">
      <AcceptInvite />
    </AuthCard>
  );
}
