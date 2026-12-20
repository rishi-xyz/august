import type { Metadata } from "next";

import { AuthCard } from "@/components/auth/auth-card";
import { VerifyMagicLink } from "@/components/auth/verify-magic-link";

/** Page title. */
export const metadata: Metadata = { title: "Signing in" };

/** Where the sign-in email links: exchanges the link's token for a session. */
export default function VerifyPage() {
  return (
    <AuthCard title="Signing in">
      <VerifyMagicLink />
    </AuthCard>
  );
}
