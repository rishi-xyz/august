import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it, vi } from "vitest";

import { aFlow, aVersion } from "../../../test/fixtures/flows";
import { withSession } from "../../../test/fixtures/session";

import { FlowVersions } from "./flow-versions";
import { FlowsTable } from "./flows-table";
import { VersionDetail } from "./version-detail";

vi.mock("next/navigation", () => ({ useRouter: () => ({ refresh: vi.fn() }) }));

const approved = aVersion(1, { status: "approved", approved_at: "2026-12-22T10:00:00Z" });
const healed = aVersion(2, { status: "healed", healed_from: "v1" });

const now = Date.parse("2026-12-24T09:00:00Z");

describe("FlowsTable", () => {
  const repo = {
    id: aFlow().repo_id,
    full_name: "acme/web",
    default_branch: "main",
    enabled: true,
  };

  it("shows what is replayed, what waits for review and the last result", () => {
    const played = aFlow({
      approved_version: 1,
      pending_review: 2,
      smoke: true,
      last_run: {
        flow_run_id: "fr1",
        run_id: "r1",
        version: 1,
        mode: "heal",
        status: "failed",
        created_at: "2026-12-22T09:00:00Z",
      },
    });
    const html = renderToStaticMarkup(
      <FlowsTable org="acme" flows={[played]} repos={[repo]} now={now} />,
    );
    for (const text of [
      "acme/web · smoke test",
      "v1",
      "2 to review",
      "Failed",
      "with healing v1",
      "2 days ago",
    ]) {
      expect(html).toContain(text);
    }
    expect(html).toContain(`href="/acme/flows/${played.id}"`);
    expect(html).toContain('href="/acme/runs/r1/flows/fr1"');
  });

  it("copes with a flow that was never played, in a repository that is gone", () => {
    const html = renderToStaticMarkup(
      <FlowsTable org="acme" flows={[aFlow()]} repos={[]} now={now} />,
    );
    expect(html).toContain("Not played yet");
    expect(html).toContain("A removed repository");
  });
});

describe("VersionDetail", () => {
  const render = (version = healed, mayApprove = true) =>
    renderToStaticMarkup(
      withSession(
        "member",
        <VersionDetail
          org="acme"
          version={version}
          versions={[healed, approved]}
          mayApprove={mayApprove}
        />,
      ),
    );

  it("compares a healed version with the one it healed, and offers to approve it", () => {
    const html = render();
    expect(html).toContain("compared with version 1");
    expect(html).toMatch(/<del.*v1.*<ins.*v2/s);
    expect(html).toContain("Approve as a test");
    expect(html).toContain("instead of version 1, which is retired");
    expect(html).toContain("/versions/2/export");
  });

  it("says the steps in words, and warns when none of them checks a result", () => {
    expect(render()).toContain("Open /signup");
    expect(render()).toContain("never checks a result");
    const target = { kind: "text", value: "Welcome" } as const;
    const html = render(aVersion(3, { steps: [{ action: "assert_visible", target }] }));
    expect(html).toContain("Check that “Welcome” is visible");
    expect(html).not.toContain("never checks a result");
  });

  it("offers no approval to a viewer or for the approved version", () => {
    expect(render(healed, false)).not.toContain("Approve as a test");
    const html = render(approved);
    expect(html).not.toContain("Approve as a test");
    expect(html).not.toContain("<ins");
  });

  it("shows model text and files as plain text, and counts the files left out", () => {
    const files = Array.from({ length: 250 }, (_, i) => `src/<b>${String(i)}.ts`);
    const html = render(aVersion(3, { description: "<script>x</script>", coverage_files: files }));
    expect(html).not.toContain("<script>");
    expect(html).toContain("250 files");
    expect(html).toContain("src/&lt;b&gt;199.ts");
    expect(html).not.toContain("200.ts");
    expect(html).toMatch(/and (<!-- -->)?50(<!-- -->)? more/);
  });
});

describe("FlowVersions", () => {
  it("links every version and marks the one on the page", () => {
    const html = renderToStaticMarkup(
      <FlowVersions org="acme" versions={[healed, approved]} current={healed} now={now} />,
    );
    expect(html.match(/aria-current="page"/g)).toHaveLength(1);
    expect(html).toContain("?version=1");
    expect(html).toContain(", healing version 1");
    expect(html).toContain("Approved <time");
  });
});
