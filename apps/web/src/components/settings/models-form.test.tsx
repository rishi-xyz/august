import type { ModelSettings } from "@august/shared";
import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it, vi } from "vitest";

import { withSession } from "../../../test/fixtures/session";

import { ModelsForm } from "./models-form";
import { ModelsInUse } from "./models-in-use";

vi.mock("next/navigation", () => ({ useRouter: () => ({ refresh: vi.fn() }) }));

const byDefault: ModelSettings = {
  own: false,
  provider: "anthropic",
  has_key: false,
  models: { explore: "claude-sonnet-5-5", judge: "claude-haiku-5-5" },
  overrides: {},
  prices: {},
};
const own: ModelSettings = {
  ...byDefault,
  own: true,
  provider: "kimi",
  has_key: true,
  model: "k3",
  models: { explore: "k3", judge: "k3" },
  prices: { k3: { input: "0.6", output: "2.5" } },
};

const render = (settings: ModelSettings) =>
  renderToStaticMarkup(
    withSession(
      "admin",
      <>
        <ModelsInUse settings={settings} />
        <ModelsForm settings={settings} />
      </>,
    ),
  );

describe("the models page", () => {
  it("names August's default, with nothing to check or undo", () => {
    const html = render(byDefault);
    expect(html).toMatch(/default \(Anthropic\)/);
    expect(html).toMatch(/Judge a result.*claude-haiku-5-5/s);
    expect(html).not.toContain("Check the models");
    expect(html).toMatch(/<input[^>]*id="api-key"[^>]*required/);
  });

  it("lists no models when nothing would answer", () => {
    const html = render({
      own: false,
      has_key: false,
      models: byDefault.models,
      overrides: {},
      prices: {},
    });
    expect(html).toContain("no AI provider set up here");
    expect(html).not.toContain("claude-haiku-5-5");
  });

  it("keeps a stored key, and asks the price of each model", () => {
    const html = render(own);
    expect(html).toContain("Leave this empty to keep it.");
    expect(html).not.toMatch(/<input[^>]*id="api-key"[^>]*required/);
    expect(html).toMatch(/<input[^>]*id="price-output-k3"[^>]*value="2.5"/);
    expect(html).toContain("Check the models");
  });
});
