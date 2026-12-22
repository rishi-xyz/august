import type { Metadata } from "next";
import { Suspense } from "react";

import { PanelSkeleton } from "@/components/app/page-skeleton";
import { ConnectGitHub } from "@/components/repos/connect-github";
import { GitHubResult } from "@/components/repos/github-result";
import { Badge } from "@/components/ui/badge";
import { ButtonLink } from "@/components/ui/button-link";
import { AlertIcon, CheckIcon } from "@/components/ui/icons";
import { Panel } from "@/components/ui/page-header";
import { Table, Td, Th } from "@/components/ui/table";
import { orgPath } from "@/config/routes";
import { getFeatures, getOrg, serverApi } from "@/lib/api/server";

/** Page title. */
export const metadata: Metadata = { title: "GitHub" };

type Props = PageProps<"/[org]/settings/github">;

async function GitHubSettings({ params, searchParams }: Pick<Props, "params" | "searchParams">) {
  const { org } = await getOrg((await params).org);
  const api = await serverApi(orgPath(org.slug, "settings", "github"));
  const [installations, features] = await Promise.all([
    api.get("/v1/orgs/{org}/github/installations", { path: { org: org.slug } }),
    getFeatures(),
  ]);
  const connected = installations.length > 0;
  return (
    <>
      <GitHubResult params={await searchParams} />
      <Panel
        title="GitHub accounts"
        description="August reads your code to test it and reports on commits and pull requests. It never writes code, branches or pull requests."
        actions={
          connected ? (
            <ButtonLink href={orgPath(org.slug, "repos")} variant="ghost" size="sm">
              View repos
            </ButtonLink>
          ) : null
        }
      >
        {connected ? (
          <Table caption="Connected GitHub accounts">
            <thead>
              <tr>
                <Th>Account</Th>
                <Th>Status</Th>
              </tr>
            </thead>
            <tbody>
              {installations.map((installation) => (
                <tr key={installation.id}>
                  <Td className="font-medium">{installation.account_login}</Td>
                  <Td>
                    {installation.suspended ? (
                      <Badge tone="blocked" icon={<AlertIcon className="size-3" />}>
                        Suspended on GitHub
                      </Badge>
                    ) : (
                      <Badge tone="passed" icon={<CheckIcon className="size-3" />}>
                        Connected
                      </Badge>
                    )}
                  </Td>
                </tr>
              ))}
            </tbody>
          </Table>
        ) : null}
        <div>
          <ConnectGitHub
            org={org}
            features={features}
            {...(connected
              ? { label: "Add an account or change repositories", variant: "secondary" as const }
              : {})}
          />
        </div>
      </Panel>
    </>
  );
}

/** `/[org]/settings/github`: the connected GitHub accounts; the App's install flow returns here with its result. */
export default function GitHubSettingsPage({ params, searchParams }: Props) {
  return (
    <Suspense fallback={<PanelSkeleton />}>
      <GitHubSettings params={params} searchParams={searchParams} />
    </Suspense>
  );
}
