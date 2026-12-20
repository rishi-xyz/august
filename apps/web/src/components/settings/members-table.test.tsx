import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it, vi } from "vitest";

import { ada, member, withSession } from "../../../test/fixtures/session";

import { MembersTable } from "./members-table";

vi.mock("next/navigation", () => ({
  useRouter: () => ({ refresh: vi.fn() }),
  usePathname: () => "/acme/settings/members",
}));

const members = [
  member(ada.id, ada.email, "admin"),
  member("00000000-0000-7000-8000-0000000000b2", "owner@example.com", "owner"),
  member("00000000-0000-7000-8000-0000000000c3", "dev@example.com", "member"),
];

const render = (role: Parameters<typeof withSession>[0]) =>
  renderToStaticMarkup(withSession(role, <MembersTable members={members} selfId={ada.id} />));

describe("MembersTable", () => {
  it("lets an admin change non-owners, without offering Owner, and never touch owners", () => {
    const html = render("admin");
    expect(html).toContain('aria-label="Remove dev@example.com"');
    expect(html).not.toContain('aria-label="Remove owner@example.com"');
    expect(html).toContain("Role of dev@example.com");
    expect(html).not.toContain("Role of owner@example.com");
    expect(html).not.toContain('<option value="owner"');
  });

  it("lets an owner manage everyone, Owner included", () => {
    const html = render("owner");
    expect(html).toContain('aria-label="Remove owner@example.com"');
    expect(html).toContain('<option value="owner"');
  });

  it("shows a viewer plain roles and no actions", () => {
    const html = render("viewer");
    expect(html).not.toContain("<select");
    expect(html).not.toContain("Remove");
    expect(html).toContain(">Owner<");
  });

  it("marks the signed-in user's own row and offers to leave", () => {
    const html = render("admin");
    expect(html).toContain(">You<");
    expect(html).toContain('aria-label="Leave Acme"');
  });
});
