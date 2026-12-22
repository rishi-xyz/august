import type { Metadata } from "next";
import { Suspense } from "react";

import { PageSkeleton } from "@/components/app/page-skeleton";
import { ManagedRepoPage, readRepoSetup } from "@/components/repos/managed-repo-page";
import { SetupProposal } from "@/components/setup/setup-proposal";
import { orgPath, repoSecretsSegment } from "@/config/routes";

/** Page title. */
export const metadata: Metadata = { title: "Set up a repository" };

/** `/[org]/repos/[repo]/setup`: proposes an august.yml, which a person reviews and adds on GitHub. */
export default function RepoSetupPage({ params }: PageProps<"/[org]/repos/[repo]/setup">) {
  return (
    <Suspense fallback={<PageSkeleton />}>
      <ManagedRepoPage
        params={params}
        segment="setup"
        title="Set up"
        description="august.yml tells August how to build, start and test the app. It's optional: without one, a run uses what August detects."
        render={async (context) => {
          const { api, org, repo } = context;
          const [setup, secrets] = await Promise.all([
            readRepoSetup(context),
            api.get("/v1/orgs/{org}/repos/{repo_id}/secrets", {
              path: { org: org.slug, repo_id: repo.id },
            }),
          ]);
          return (
            <SetupProposal
              repoId={repo.id}
              setup={setup}
              storedSecrets={secrets.map((s) => s.name)}
              secretsHref={orgPath(org.slug, "repos", repo.id, repoSecretsSegment)}
            />
          );
        }}
      />
    </Suspense>
  );
}
