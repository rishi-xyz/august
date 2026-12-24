import type { Metadata } from "next";
import { Suspense } from "react";

import { PageSkeleton } from "@/components/app/page-skeleton";
import { ConnectGitHub } from "@/components/repos/connect-github";
import { OnboardingSteps } from "@/components/repos/onboarding-steps";
import { ButtonLink } from "@/components/ui/button-link";
import { PageHeader } from "@/components/ui/page-header";
import { onboardingSegment, orgPath } from "@/config/routes";
import { getFeatures, getOrg, serverApi } from "@/lib/api/server";

/** Page title. */
export const metadata: Metadata = { title: "Get started" };

async function Onboarding({ params }: Pick<PageProps<"/[org]/onboarding">, "params">) {
  const { org } = await getOrg((await params).org);
  const api = await serverApi(orgPath(org.slug, onboardingSegment));
  const path = { org: org.slug };
  const [installations, repos, runs, features] = await Promise.all([
    api.get("/v1/orgs/{org}/github/installations", { path }),
    api.get("/v1/orgs/{org}/repos", { path }),
    api.get("/v1/orgs/{org}/runs", { path, query: { limit: 20 } }),
    getFeatures(),
  ]);
  return (
    <>
      <PageHeader
        title={`Get ${org.name} started`}
        description="Three steps to the first run. You can leave and come back; this page follows what's done."
      />
      {runs.runs.some((run) => !run.dry_run) ? (
        <div>
          <ButtonLink href={orgPath(org.slug, "runs")} size="sm">
            Go to runs
          </ButtonLink>
        </div>
      ) : null}
      <OnboardingSteps
        steps={[
          {
            title: "Connect GitHub",
            description:
              "Install the August App on the repositories it should test. It only reads code.",
            done: installations.length > 0,
            action: <ConnectGitHub org={org} features={features} />,
          },
          {
            title: "Turn on a repository",
            description: "Pull requests and pushes to its default branch then start runs.",
            done: repos.some((repo) => repo.enabled),
            action: (
              <ButtonLink href={orgPath(org.slug, "repos")} size="sm">
                Choose repositories
              </ButtonLink>
            ),
          },
          {
            title: "See the first run",
            description: "Open or update a pull request, and the run shows up here and on GitHub.",
            done: runs.runs.some((run) => !run.dry_run),
            action: (
              <ButtonLink href={orgPath(org.slug, "runs")} size="sm">
                Go to runs
              </ButtonLink>
            ),
          },
        ]}
      />
    </>
  );
}

/** `/[org]/onboarding`: the first-run checklist, worked out from what the org already has. */
export default function OnboardingPage({ params }: PageProps<"/[org]/onboarding">) {
  return (
    <Suspense fallback={<PageSkeleton />}>
      <Onboarding params={params} />
    </Suspense>
  );
}
