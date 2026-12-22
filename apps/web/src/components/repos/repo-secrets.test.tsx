import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it, vi } from "vitest";

import { withSession } from "../../../test/fixtures/session";

import { RepoSecrets } from "./repo-secrets";

vi.mock("next/navigation", () => ({ useRouter: () => ({ refresh: vi.fn() }) }));

const stripe = {
  name: "STRIPE_KEY",
  created_at: "2026-12-01T09:00:00Z",
  updated_at: "2026-12-20T09:00:00Z",
};

const render = (secrets: (typeof stripe)[], proposed: string[]) =>
  renderToStaticMarkup(
    withSession("admin", <RepoSecrets repoId="r1" secrets={secrets} proposed={proposed} />),
  );

describe("RepoSecrets", () => {
  it("lists secrets with when their value was set, each replaceable and deletable", () => {
    const html = render([stripe], []);
    expect(html).toContain("Dec 20, 2026");
    expect(html).toContain('aria-label="Replace the value of STRIPE_KEY"');
    expect(html).toContain('aria-label="Delete STRIPE_KEY"');
    expect(html).not.toContain("needs a value for");
  });

  it("points out the proposal's names that have no value", () => {
    const html = render([stripe], ["STRIPE_KEY", "TEST_ADMIN_PASSWORD"]);
    expect(html).toMatch(/needs a value for.*>TEST_ADMIN_PASSWORD</s);
    expect(html).not.toContain(">STRIPE_KEY</button>");
  });

  it("says when there are none", () => {
    expect(render([], [])).toContain("No secrets yet");
  });
});
