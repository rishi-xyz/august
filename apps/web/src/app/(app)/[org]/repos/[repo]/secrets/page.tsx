import type { Metadata } from "next";
import { Suspense } from "react";

import { PageSkeleton } from "@/components/app/page-skeleton";
import { ManagedRepoPage, readRepoSetup } from "@/components/repos/managed-repo-page";
import { RepoSecrets } from "@/components/repos/repo-secrets";
import { repoSecretsSegment } from "@/config/routes";

/** Page title. */
export const metadata: Metadata = { title: "Secrets" };

/** `/[org]/repos/[repo]/secrets`: the values august.yml names, which people set but never read back. */
export default function RepoSecretsPage({ params }: PageProps<"/[org]/repos/[repo]/secrets">) {
  return (
    <Suspense fallback={<PageSkeleton />}>
      <ManagedRepoPage
        params={params}
        segment={repoSecretsSegment}
        title="Secrets of"
        description="Values the app or its test users need, such as API keys in test mode. august.yml names them, and a run passes them on as environment variables."
        render={async (context) => {
          const { api, org, repo } = context;
          const [secrets, setup] = await Promise.all([
            api.get("/v1/orgs/{org}/repos/{repo_id}/secrets", {
              path: { org: org.slug, repo_id: repo.id },
            }),
            readRepoSetup(context),
          ]);
          return <RepoSecrets repoId={repo.id} secrets={secrets} proposed={setup?.secrets ?? []} />;
        }}
      />
    </Suspense>
  );
}
