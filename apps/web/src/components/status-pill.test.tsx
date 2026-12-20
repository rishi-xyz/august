import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";

import { StatusPill } from "./status-pill";

describe("StatusPill", () => {
  it.each([
    ["passed", "Passed", "text-status-passed"],
    ["failed", "Failed", "text-status-failed"],
    ["testing", "Testing", "text-status-running"],
    ["timed_out", "Timed out", "text-status-failed"],
    ["blocked", "Blocked", "text-status-blocked"],
  ] as const)("%s shows %j with an icon in its status colour", (status, label, color) => {
    const html = renderToStaticMarkup(<StatusPill status={status} />);
    expect(html).toContain(label);
    expect(html).toContain(color);
    expect(html).toContain("<svg");
  });
});
