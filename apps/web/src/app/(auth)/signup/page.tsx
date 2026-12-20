import type { Metadata } from "next";
import Link from "next/link";
import { Suspense } from "react";

import { AuthCard } from "@/components/auth/auth-card";
import { SignInOptions, SignInOptionsSkeleton } from "@/components/auth/sign-in-options";
import { loginPath } from "@/config/routes";

/** Page title. */
export const metadata: Metadata = { title: "Create your account" };

/**
 * Sign up: the same two flows as sign-in, because the first sign-in creates
 * the account. Worded for a first visit, then org creation follows.
 */
export default function SignupPage({ searchParams }: PageProps<"/signup">) {
  return (
    <AuthCard
      title="Start free with August"
      description="Your account is created the first time you sign in. Next, you'll name your org and connect GitHub."
      footer={
        <>
          Already have an account?{" "}
          <Link
            href={loginPath}
            className="font-medium text-foreground underline underline-offset-4"
          >
            Sign in
          </Link>
        </>
      }
    >
      <Suspense fallback={<SignInOptionsSkeleton />}>
        <SignInOptions searchParams={searchParams} />
      </Suspense>
    </AuthCard>
  );
}
