import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it, vi } from "vitest";

import { withSession } from "../../../test/fixtures/session";

import { TokensTable } from "./tokens-table";

vi.mock("next/navigation", () => ({ useRouter: () => ({ refresh: vi.fn() }) }));

const ci = {
  id: "t1",
  name: "CI <main>",
  prefix: "aug_abcdefgh",
  scope: "runner" as const,
  created_at: "2026-12-01T09:00:00Z",
};

describe("TokensTable", () => {
  it("shows each token's prefix and last use, and offers to revoke it", () => {
    const html = renderToStaticMarkup(
      withSession(
        "admin",
        <TokensTable tokens={[ci, { ...ci, id: "t2", last_used_at: "2026-12-20T09:00:00Z" }]} />,
      ),
    );
    expect(html).toContain("aug_abcdefgh…");
    expect(html).toContain("Never");
    expect(html).toContain("Dec 20, 2026");
    expect(html).toContain('aria-label="Revoke CI &lt;main&gt;"');
  });

  it("says the runner works without one", () => {
    const html = renderToStaticMarkup(withSession("admin", <TokensTable tokens={[]} />));
    expect(html).toContain("works without one");
  });
});
