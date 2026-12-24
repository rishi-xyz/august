import { describe, expect, it } from "vitest";

import { aPhase } from "../../test/fixtures/runs";

import { triedControls, triedRoutes } from "./tried";

const flows = (summary: Record<string, unknown>) => [
  aPhase("boot", 0, 1),
  aPhase("flows", 1, 2, { summary }),
];

describe("triedControls", () => {
  it("puts controls that need a look first and drops what it does not know", () => {
    const control = (name: string, outcome: unknown) => ({
      name,
      role: "button",
      page: "/",
      outcome,
    });
    const phases = flows({
      control_results: [
        control("Save", "worked"),
        control("Forged", "<b>"),
        null,
        { ...control("Pay", "failed"), note: "something covers it" },
      ],
    });
    expect(triedControls(phases)).toEqual([
      { name: "Pay", kind: "button", page: "/", outcome: "failed", note: "something covers it" },
      { name: "Save", kind: "button", page: "/", outcome: "worked" },
    ]);
    expect(triedControls(flows({ control_results: "x" }))).toEqual([]);
    expect(triedControls([])).toEqual([]);
  });
});

describe("triedRoutes", () => {
  it("reads routes the same way", () => {
    const route = { route: "POST /api/orders", kind: "request", tried: 9, outcome: "held" };
    expect(triedRoutes(flows({ route_results: [route] }))).toEqual([
      { name: "POST /api/orders", kind: "request", outcome: "held" },
    ]);
  });
});
