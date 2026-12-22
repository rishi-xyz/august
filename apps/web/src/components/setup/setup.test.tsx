import type { RepoSetup } from "@august/shared";
import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it, vi } from "vitest";

import { withSession } from "../../../test/fixtures/session";

import { githubFile } from "./github-file";
import { SetupProposal } from "./setup-proposal";

vi.mock("next/navigation", () => ({ useRouter: () => ({ refresh: vi.fn() }) }));

const ready: RepoSetup = {
  id: "s1",
  repo: { id: "r1", full_name: "acme/web", default_branch: "main", enabled: true },
  repo_url: "https://github.com/acme/web",
  status: "ready",
  branch: "main",
  head_sha: "0123456789abcdef0123456789abcdef01234567",
  config: "version: 1\napp:\n  port: 3000\n",
  source: "ai",
  notes: [{ field: "app.port", reason: "next in <package.json>" }],
  warnings: [],
  secrets: [],
  created_at: "2026-12-22T09:00:00Z",
};

const render = (setup: RepoSetup | null) =>
  renderToStaticMarkup(
    withSession(
      "admin",
      <SetupProposal
        repoId="r1"
        setup={setup}
        storedSecrets={["STRIPE_KEY"]}
        secretsHref="/acme/repos/r1/secrets"
        dryRun={<p>the dry run</p>}
      />,
    ),
  );

describe("githubFile", () => {
  it("prefills GitHub's new-file page, keeping slashes in the branch", () => {
    const { href, prefilled } = githubFile({ ...ready, branch: "release/v1 #2" });
    const url = new URL(href);
    expect(prefilled).toBe(true);
    expect(url.pathname).toBe("/acme/web/new/release/v1%20%232");
    expect(url.searchParams.get("filename")).toBe("august.yml");
    expect(url.searchParams.get("value")).toBe(ready.config);
  });

  it("opens the editor of an existing file, and leaves out a file too long for a link", () => {
    expect(githubFile({ ...ready, current_path: ".github/august.yml" })).toEqual({
      href: "https://github.com/acme/web/edit/main/.github/august.yml",
      prefilled: false,
    });
    const long = githubFile({ ...ready, config: "x".repeat(8000) });
    expect(long.prefilled).toBe(false);
    expect(long.href).not.toContain("value=");
  });
});

describe("SetupProposal", () => {
  it("offers to propose, waits, and reports a failure with a retry", () => {
    expect(render(null)).toContain("Propose august.yml");
    expect(render({ ...ready, status: "pending" })).toContain("Working out how to run acme/web");
    const failed = render({ ...ready, status: "failed", error: "The branch main is missing." });
    expect(failed).toContain("The branch main is missing.");
    expect(failed).toContain("Try again");
  });

  it("shows the file as a diff with its reasons, escaped, and links to GitHub", () => {
    const html = render(ready);
    expect(html).toContain("<ins");
    expect(html).toContain("next in &lt;package.json&gt;");
    expect(html).toContain("Create on GitHub");
    expect(html).not.toContain("Secrets it needs");
  });

  it("lists warnings and secrets, and asks to paste over an existing file", () => {
    const html = render({
      ...ready,
      current_path: "august.yml",
      current_content: "version: 1\n",
      warnings: ["No port."],
      secrets: ["STRIPE_KEY", "TEST_ADMIN_PASSWORD"],
    });
    expect(html).toContain("No port.");
    expect(html).toMatch(/STRIPE_KEY.*Set.*TEST_ADMIN_PASSWORD.*No value/s);
    expect(html).toContain('href="/acme/repos/r1/secrets"');
    expect(html).toContain("Edit on GitHub");
    expect(html).toContain("paste it over august.yml");
  });

  it("has nothing to add when the repository already has the file", () => {
    const html = render({
      ...ready,
      current_path: "august.yml",
      current_content: ready.config ?? "",
    });
    expect(html).toContain("nothing to add");
    expect(html).not.toContain("Edit on GitHub");
  });
});
