import { describe, expect, it } from "vitest";

import { targetCode } from "../../../../agent/src/explore/target";
import { stepCode, type Step } from "../../../../agent/src/explore/steps";

import { checksSomething, errorText, plannedStepText, stepText } from "./steps";

const title = { kind: "label", value: "Title" } as const;
const save = { kind: "role", value: "button", name: 'Save "all"' } as const;

describe("stepText", () => {
  // The code comes from the agent itself, so a change to what it writes fails here (LR-005).
  it.each<[Step, string]>([
    [{ action: "goto", url: "/cart?a=1" }, "Open /cart?a=1"],
    [{ action: "click", target: save }, 'Click the “Save "all"” button'],
    [{ action: "click", target: { kind: "text", value: "Add" } }, "Click “Add”"],
    [{ action: "fill", target: title, value: "Buy milk" }, "Type “Buy milk” into “Title”"],
    [{ action: "fill", target: title, value: "a{{email}}b" }, "Type “a{email}b” into “Title”"],
    [{ action: "fill", target: title, value: "" }, "Clear “Title”"],
    [{ action: "select", target: title, option: "Two" }, "Choose “Two” in “Title”"],
    [{ action: "press", target: title, key: "Enter" }, "Press Enter in “Title”"],
    [
      { action: "assert_visible", target: { kind: "role", value: "alert" } },
      "Check that the alert is visible",
    ],
    [
      { action: "assert_text", target: { kind: "testId", value: "total" }, text: "$5" },
      "Check that the element with test ID “total” says “$5”",
    ],
    [
      { action: "wait_for", target: { kind: "css", value: "ul > li" } },
      "Wait for the element ul > li",
    ],
  ])("says %j in words", (step, text) => {
    expect(stepText({ code: stepCode(step) })).toBe(text);
    expect(plannedStepText(step)).toBe(text);
  });

  it("leaves code it doesn't know as it is", () => {
    expect(stepText({ code: "await page.reload();" })).toBe("await page.reload();");
  });
});

describe("checksSomething", () => {
  it("needs a check, not only clicks and waits", () => {
    expect(checksSomething([{ action: "wait_for" }])).toBe(false);
    expect(checksSomething([{ action: "wait_for" }, { action: "assert_visible" }])).toBe(true);
  });
});

describe("errorText", () => {
  const error = (count: number) => `${targetCode(save)} matches ${String(count)} elements; name`;

  it("explains a target that is missing or matches several elements", () => {
    expect(errorText(error(0))).toBe('The “Save "all"” button isn\'t on the page.');
    expect(errorText(error(3))).toContain("3 elements on the page match the");
  });

  it("has nothing to add to other errors", () => {
    expect(errorText("Timeout 5000ms exceeded.")).toBeUndefined();
  });
});
