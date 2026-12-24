/**
 * Says a recorded step in plain words. A step result carries its Playwright
 * code, written by the agent's `stepCode` (agent/src/explore/steps.ts); this
 * reads exactly those forms back. Anything else is left as code.
 */
import type { FlowVersion, StepResult, Target } from "@august/shared";

type StepAction = StepResult["action"];

const quoted = String.raw`"(?:[^"\\]|\\.)*"`;
const value = String.raw`(?:${quoted}|vars\[${quoted}\])(?: \+ (?:${quoted}|vars\[${quoted}\]))*`;
const options = String.raw`(?:, \{ (?:name: (${quoted}), )?exact: true \})?`;

const targetCode = new RegExp(
  String.raw`page\.(?:getBy(Role|Label|TestId|Text)|(locator))\((${quoted})${options}\)`,
);
const gotoCode = new RegExp(String.raw`^await page\.goto\((${quoted})\);$`);
const callCode = new RegExp(
  String.raw`^await (?:expect\()?${targetCode.source}\)?\.(\w+)\((${value})?\);$`,
);

const kinds: Record<string, Target["kind"]> = {
  Role: "role",
  Label: "label",
  TestId: "testId",
  Text: "text",
};

const unquote = (code: string): string => JSON.parse(code) as string;

/** A fill's value: literals as they are, test-user variables as {name}. */
function valueText(code: string): string {
  return Array.from(
    code.matchAll(new RegExp(String.raw`vars\[(${quoted})\]|(${quoted})`, "g")),
    ([, name, literal]) => (name ? `{${unquote(name)}}` : unquote(literal ?? '""')),
  ).join("");
}

function targetOf([, by, , text = '""', name]: (string | undefined)[]): Target {
  return {
    kind: (by === undefined ? undefined : kinds[by]) ?? "css",
    value: unquote(text),
    ...(name === undefined ? {} : { name: unquote(name) }),
  };
}

/** An element in words: the “Save” button, “Email”, the element with test ID “save”. */
export function targetText({ kind, value: text, name }: Target): string {
  switch (kind) {
    case "role":
      return name === undefined ? `the ${text}` : `the “${name}” ${text}`;
    case "label":
    case "text":
      return `“${text}”`;
    case "testId":
      return `the element with test ID “${text}”`;
    case "css":
      return `the element ${text}`;
  }
}

/** The action each Playwright call was written for. */
const actions: Record<string, StepAction> = {
  click: "click",
  fill: "fill",
  selectOption: "select",
  press: "press",
  toBeVisible: "assert_visible",
  toContainText: "assert_text",
  waitFor: "wait_for",
};

/** A step on an element as a sentence; `input` is what it types, chooses, presses or expects. */
function sentence(action: Exclude<StepAction, "goto">, on: Target, input: string): string {
  const target = targetText(on);
  switch (action) {
    case "click":
      return `Click ${target}`;
    case "fill":
      return input === "" ? `Clear ${target}` : `Type “${input}” into ${target}`;
    case "select":
      return `Choose “${input}” in ${target}`;
    case "press":
      return `Press ${input} in ${target}`;
    case "assert_visible":
      return `Check that ${target} is visible`;
    case "assert_text":
      return `Check that ${target} says “${input}”`;
    case "wait_for":
      return `Wait for ${target}`;
  }
}

/** What a played step did, as a sentence without a full stop: “Type “Ada” into “Name””. */
export function stepText({ code }: Pick<StepResult, "code">): string {
  const url = gotoCode.exec(code)?.[1];
  if (url !== undefined) {
    return `Open ${unquote(url)}`;
  }
  const call = callCode.exec(code);
  const action = actions[call?.[5] ?? ""];
  return call && action && action !== "goto"
    ? sentence(action, targetOf(call), valueText(call[6] ?? ""))
    : code;
}

/** What a flow version's step will do, in the words {@link stepText} uses once it is played. */
export function plannedStepText(step: FlowVersion["steps"][number]): string {
  if (step.action === "goto") {
    return `Open ${step.url}`;
  }
  const input =
    "value" in step
      ? step.value.replaceAll(/\{\{(\w+)\}\}/g, "{$1}")
      : "option" in step
        ? step.option
        : "key" in step
          ? step.key
          : "text" in step
            ? step.text
            : "";
  return sentence(step.action, step.target, input);
}

/** Whether a flow's steps check any result; one that doesn't passes as long as its clicks work. */
export function checksSomething(steps: readonly Pick<StepResult, "action">[]): boolean {
  return steps.some(({ action }) => action === "assert_visible" || action === "assert_text");
}

/**
 * Why a step failed, in words, when its error is the agent's own "matches N
 * elements"; undefined for any other error, which is then shown as it is.
 */
export function errorText(error: string): string | undefined {
  const found = new RegExp(String.raw`^${targetCode.source} matches (\d+) elements`).exec(error);
  if (!found) {
    return undefined;
  }
  const target = targetText(targetOf(found));
  const count = Number(found[5]);
  return count === 0
    ? `${target.charAt(0).toUpperCase()}${target.slice(1)} isn't on the page.`
    : `${String(count)} elements on the page match ${target}, so it isn't clear which one is meant.`;
}
