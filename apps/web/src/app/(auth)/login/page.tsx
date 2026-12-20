import type { Metadata } from "next";
import Link from "next/link";
import { Suspense } from "react";

import { AuthCard } from "@/components/auth/auth-card";
import { SignInOptions, SignInOptionsSkeleton } from "@/components/auth/sign-in-options";
import { signupPath } from "@/config/routes";

/** Page title. */
export const metadata: Metadata = { title: "Sign in" };

/** Sign in with GitHub or an email link (.docs/04-frontend/auth-and-rbac.md). */
export default function LoginPage({ searchParams }: PageProps<"/login">) {
  return (
    <AuthCard
      title="Sign in to August"
      footer={
        <>
          New to August?{" "}
          <Link
            href={signupPath}
            className="font-medium text-foreground underline underline-offset-4"
          >
            Create an account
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
