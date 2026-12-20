import { describe, expect, it } from "vitest";

import { orgAs } from "../../test/fixtures/session";

import { assignableRoles, can, canManageRole } from "./rbac";

describe("rbac (UI mirror of backend/internal/rbac)", () => {
  it("reads capabilities from the org", () => {
    expect(can(orgAs("admin"), "manage_members")).toBe(true);
    expect(can(orgAs("member"), "manage_members")).toBe(false);
    expect(can(orgAs("admin"), "manage_org")).toBe(false);
  });

  it("lets only owners grant Owner", () => {
    expect(assignableRoles("owner")).toEqual(["owner", "admin", "member", "viewer"]);
    expect(assignableRoles("admin")).toEqual(["admin", "member", "viewer"]);
  });

  it("lets only owners change or remove owners", () => {
    expect(canManageRole("owner", "owner")).toBe(true);
    expect(canManageRole("admin", "owner")).toBe(false);
    expect(canManageRole("admin", "member")).toBe(true);
  });
});
