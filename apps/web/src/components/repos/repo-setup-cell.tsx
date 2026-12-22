"use client";

import type { Repo } from "@august/shared";
import Link from "next/link";

import { useOrg } from "@/components/app/session";
import { buttonClassName } from "@/components/ui/button";
import { orgPath } from "@/config/routes";
import { can } from "@/lib/rbac";

/** Leads to the repository's setup wizard, for those who manage repos. */
export function RepoSetupCell({ repo }: { repo: Repo }) {
  const org = useOrg();
  if (!can(org, "manage_repos")) {
    return null;
  }
  return (
    <Link
      href={orgPath(org.slug, "repos", repo.id, "setup")}
      aria-label={`Set up ${repo.full_name}`}
      className={buttonClassName("ghost", "sm")}
    >
      Set up
    </Link>
  );
}
