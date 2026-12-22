import { orgPath } from "@/config/routes";
import { firstParam } from "@/lib/search-params";

import { getOrg, serverApi } from "./server";

/** The props of a page below `/[org]` that filters through its URL. */
export interface ListPageProps {
  params: Promise<{ org: string }>;
  searchParams: Promise<Record<string, string | string[] | undefined>>;
}

/** What every such page reads first: the org, its repositories, and the one the URL picks. */
export async function readListPage({ params, searchParams }: ListPageProps, segment: string) {
  const { org } = await getOrg((await params).org);
  const query = await searchParams;
  const path = orgPath(org.slug, segment);
  const api = await serverApi(path);
  const repos = await api.get("/v1/orgs/{org}/repos", { path: { org: org.slug } });
  // Anything the URL holds that isn't a known value is ignored.
  const repo = repos.find((r) => r.id === firstParam(query.repo))?.id;
  return { org, query, path, api, repos, repo };
}
