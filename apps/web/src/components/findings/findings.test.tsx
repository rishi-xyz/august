import type { Finding, InboxFinding } from "@august/shared";
import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it, vi } from "vitest";

import { findingPlace, groupByKind, isUnresolved } from "@/lib/findings";

import { aFinding, found } from "../../../test/fixtures/findings";
import { withSession } from "../../../test/fixtures/session";

import { FindingBody } from "./finding-body";
import { FindingHistory } from "./finding-history";
import { FindingsList } from "./findings-list";
import { TriageActions } from "./triage-actions";

vi.mock("next/navigation", () => ({ useRouter: () => ({ refresh: vi.fn() }) }));

describe("findings", () => {
  it("places a finding at its line, file or URL", () => {
    const at = (location: NonNullable<Finding["location"]>) => findingPlace(aFinding({ location }));
    expect(at({ file: "a.ts", line: 3 })).toBe("a.ts:3");
    expect(at({ file: "a.ts", url: "/x" })).toBe("a.ts");
    expect(at({ url: "/x" })).toBe("/x");
    expect(findingPlace(aFinding())).toBe("");
  });

  it("groups by kind in a fixed order and drops empty kinds", () => {
    const groups = groupByKind([
      found(aFinding({ id: "1", kind: "info" })),
      found(aFinding({ id: "2", kind: "blocker" })),
      found(aFinding({ id: "3", kind: "info" })),
    ]);
    expect(groups.map((g) => [g.kind, g.findings.map((f) => f.finding.id)])).toEqual([
      ["blocker", ["2"]],
      ["info", ["1", "3"]],
    ]);
  });

  it("counts an acknowledged finding as a problem still", () => {
    const unresolved = (["open", "acknowledged", "not_a_bug", "fixed"] as const).filter((status) =>
      isUnresolved(aFinding({ status })),
    );
    expect(unresolved).toEqual(["open", "acknowledged"]);
  });
});

describe("FindingsList", () => {
  const items: InboxFinding[] = [found(aFinding({ title: "<b>Cart</b>" }), { pr_number: 7 })];

  it("links each finding and says where it was found, as text", () => {
    const html = renderToStaticMarkup(
      withSession("member", <FindingsList findings={items} status="open" />),
    );
    expect(html).toContain('href="/acme/findings/f1"');
    expect(html).toContain("&lt;b&gt;Cart&lt;/b&gt;");
    expect(html).toContain("acme/web · PR #7");
    expect(html).toContain("Bugs (1)");
    expect(html).toContain("Select all");
  });

  it("offers a viewer no triage", () => {
    const html = renderToStaticMarkup(
      withSession("viewer", <FindingsList findings={items} status="open" />),
    );
    expect(html).not.toContain("checkbox");
    expect(html).not.toContain("Acknowledge");
  });
});

describe("TriageActions", () => {
  const actions = (status: Finding["status"], findings: InboxFinding[]) =>
    renderToStaticMarkup(
      withSession("member", <TriageActions findings={findings} status={status} />),
    );

  it("offers what fits the status", () => {
    const one = [found(aFinding())];
    expect(actions("open", one)).toContain("Acknowledge");
    expect(actions("acknowledged", one)).toMatch(/Reopen.*Not a bug/s);
    expect(actions("not_a_bug", one)).not.toContain("Hide it");
  });

  it("offers the flow's scope only when every finding is of a flow", () => {
    const inFlow = found(aFinding({ location: { flow_id: "w1" } }));
    expect(actions("open", [inFlow])).toContain("same flow");
    expect(actions("open", [inFlow, found(aFinding())])).not.toContain("same flow");
  });
});

describe("FindingBody and FindingHistory", () => {
  it("shows replays, and a fix only as a suggestion", () => {
    const finding = aFinding({
      reproduction: { attempts: 3, failures: 2 },
      suggested_fix: "Check <the> cart.",
    });
    const html = renderToStaticMarkup(<FindingBody finding={finding} />);
    expect(html).toContain("Failed again in 2 of 3");
    expect(html).toContain("Check &lt;the&gt; cart.");
    expect(html).toContain("August never applies it");
  });

  it("links every run that had it", () => {
    const history = [
      {
        finding_id: "f1",
        run_id: "r1",
        run_created_at: "2026-12-20T10:00:00Z",
        branch: "main",
        status: "acknowledged" as const,
        is_new: false,
      },
    ];
    const html = renderToStaticMarkup(
      <FindingHistory org="acme" history={history} now={Date.parse("2026-12-20T12:00:00Z")} />,
    );
    for (const text of ['href="/acme/runs/r1"', "main", "Known", "Acknowledged", "2 h ago"]) {
      expect(html).toContain(text);
    }
  });
});
