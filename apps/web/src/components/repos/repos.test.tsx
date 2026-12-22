import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it, vi } from "vitest";

import { orgAs, withSession } from "../../../test/fixtures/session";

import { ConnectGitHub } from "./connect-github";
import { GitHubResult } from "./github-result";
import { OnboardingSteps } from "./onboarding-steps";
import { ReposTable } from "./repos-table";

vi.mock("next/navigation", () => ({ useRouter: () => ({ refresh: vi.fn() }) }));

const features = { github_sign_in: true, github_app: true };

describe("ConnectGitHub", () => {
  it("starts the install through the API for those who manage repos", () => {
    const html = renderToStaticMarkup(<ConnectGitHub org={orgAs("admin")} features={features} />);
    expect(html).toContain('href="/api/v1/orgs/acme/github/install"');
  });

  it("explains instead of linking when the caller or the server can't", () => {
    const member = renderToStaticMarkup(
      <ConnectGitHub org={orgAs("member")} features={features} />,
    );
    expect(member).toContain("Ask an owner or admin");
    expect(member).not.toContain("href");
    const noApp = renderToStaticMarkup(
      <ConnectGitHub org={orgAs("owner")} features={{ ...features, github_app: false }} />,
    );
    expect(noApp).toContain("set up on this server");
    expect(noApp).not.toContain("href");
  });
});

describe("GitHubResult", () => {
  it.each([
    [{ github: "connected" }, "GitHub is connected"],
    [{ github: "requested" }, "Waiting for approval"],
    [{ error: "github_claimed" }, "connected to another org"],
    [{ error: "anything-else" }, "work"],
  ])("%j", (params, want) => {
    expect(renderToStaticMarkup(<GitHubResult params={params} />)).toContain(want);
  });

  it("shows nothing on an ordinary visit or for an unknown outcome", () => {
    expect(renderToStaticMarkup(<GitHubResult params={{}} />)).toBe("");
    expect(renderToStaticMarkup(<GitHubResult params={{ github: "constructor" }} />)).toBe("");
  });
});

describe("ReposTable", () => {
  const repos = [
    { id: "r1", full_name: "acme/web", default_branch: "main", enabled: true },
    { id: "r2", full_name: "acme/api", default_branch: "trunk", enabled: false },
  ];

  it("lets an admin switch runs, and only shows a member the state", () => {
    const admin = renderToStaticMarkup(withSession("admin", <ReposTable repos={repos} />));
    expect(admin).toContain('aria-label="Turn runs off for acme/web"');
    expect(admin).toContain('aria-label="Turn runs on for acme/api"');
    const member = renderToStaticMarkup(withSession("member", <ReposTable repos={repos} />));
    expect(member).not.toContain("<button");
    expect(member).toContain("Off");
  });
});

describe("OnboardingSteps", () => {
  it("offers only the first open step's action", () => {
    const step = (title: string, done: boolean) => ({
      title,
      done,
      description: "",
      action: <button type="button">{`Do ${title}`}</button>,
    });
    const html = renderToStaticMarkup(
      <OnboardingSteps steps={[step("one", true), step("two", false), step("three", false)]} />,
    );
    expect(html).toContain("Do two");
    expect(html).not.toContain("Do one");
    expect(html).not.toContain("Do three");
  });
});
