import type { RepoSetup } from "@august/shared";

/** Longest prefilled link we build; GitHub refuses much longer ones. */
const maxUrl = 7000;

/** Where a person adds the proposed file on GitHub. */
export interface GitHubFile {
  href: string;
  /** Whether GitHub's editor opens with the proposal in it; otherwise it has to be pasted. */
  prefilled: boolean;
}

/**
 * The link to GitHub's own editor for the proposed august.yml: "create new
 * file" with the content filled in, or "edit" for a file that exists (which
 * GitHub can't prefill). The person commits it; August never writes.
 */
export function githubFile(
  setup: Pick<RepoSetup, "repo_url" | "branch" | "current_path" | "config">,
): GitHubFile {
  const branch = setup.branch.split("/").map(encodeURIComponent).join("/");
  if (setup.current_path) {
    return { href: `${setup.repo_url}/edit/${branch}/${setup.current_path}`, prefilled: false };
  }
  const base = `${setup.repo_url}/new/${branch}?filename=august.yml`;
  const href = `${base}&value=${encodeURIComponent(setup.config ?? "")}`;
  return href.length > maxUrl ? { href: base, prefilled: false } : { href, prefilled: true };
}
