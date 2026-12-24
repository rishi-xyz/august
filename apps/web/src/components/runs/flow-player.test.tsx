import type { StepResult } from "@august/shared";
import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";

import { ConsoleLog, NetworkLog } from "./flow-logs";
import { firstStep, FlowPlayer, stepStart } from "./flow-player";

const steps: StepResult[] = [
  {
    action: "goto",
    code: "await page.goto('/')",
    status: "passed",
    duration_ms: 500,
    screenshot: "s1",
  },
  {
    action: "click",
    code: "await page.getByRole('button').click()",
    status: "failed",
    duration_ms: 1500,
    error: "Timeout <b>",
    screenshot: "s2",
    healed_from: { kind: "role", value: "button", name: "Pay" },
  },
  {
    action: "press",
    code: "await page.keyboard.press('Enter')",
    status: "skipped",
    duration_ms: 0,
  },
];

describe("FlowPlayer", () => {
  it("opens on the failed step with its screenshot, error and what was healed", () => {
    const html = renderToStaticMarkup(<FlowPlayer org="acme" steps={steps} video="v1" />);
    expect(html).toContain('src="/api/v1/orgs/acme/artifacts/s2/download"');
    expect(html).toContain("Timeout &lt;b&gt;");
    expect(html).toContain("it used to find the “Pay” button");
    expect(html).toContain('aria-pressed="false"');
    expect(html).not.toContain("<video");
  });

  it("opens on the step the URL asks for, if there is one", () => {
    const at = (open: number) =>
      renderToStaticMarkup(<FlowPlayer org="acme" steps={steps} open={open} />);
    expect(at(1)).toContain("artifacts/s1/download");
    for (const wrong of [0, 9, 1.5, NaN]) {
      expect(at(wrong)).toContain("artifacts/s2/download");
    }
  });

  it("works without steps, screenshots or a video", () => {
    const html = renderToStaticMarkup(<FlowPlayer org="acme" steps={[]} />);
    expect(html).toContain("recorded no steps");
    expect(html).not.toContain("Video");
  });

  it("starts at the last step when none failed, and finds each step in the video", () => {
    expect([firstStep(steps), firstStep(steps.slice(0, 1)), firstStep([])]).toEqual([1, 0, 0]);
    expect([stepStart(steps, 0), stepStart(steps, 2)]).toEqual([0, 2]);
  });
});

describe("logs", () => {
  it("shows console output as text and says when it is cut", () => {
    const html = renderToStaticMarkup(<ConsoleLog text="<script>x</script>" truncated />);
    expect(html).toContain("&lt;script&gt;");
    expect(html).toContain("start of a longer log");
    expect(renderToStaticMarkup(<ConsoleLog text={"\n"} truncated={false} />)).toContain("nothing");
  });

  it("marks failed requests in words or numbers, and caps the list", () => {
    const request = { method: "GET", url: "/a", status: 0, time: 5 };
    const html = renderToStaticMarkup(<NetworkLog requests={Array(501).fill(request) as []} />);
    expect(html).toContain("No response");
    expect(html).toContain("first 500 of 501");
  });
});
