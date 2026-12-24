import type { ModelSettings } from "@august/shared";
import { describe, expect, it } from "vitest";

import { draftFor, keepsKey, namedModels, toPutModels } from "./models";

const saved: ModelSettings = {
  own: true,
  provider: "custom",
  base_url: "https://models.example",
  has_key: true,
  model: "big",
  overrides: { judge: "small" },
  models: { explore: "big", judge: "small" },
  prices: { big: { input: "1", output: "2" }, small: { input: "0", output: "0" } },
};

describe("draftFor", () => {
  it("fills in the saved provider, but never its key", () => {
    expect(draftFor("custom", saved)).toMatchObject({ model: "big", apiKey: "" });
  });

  it("starts another provider empty, and any when the org has none of its own", () => {
    const empty = { baseUrl: "", model: "", overrides: {}, prices: {} };
    expect(draftFor("kimi", saved)).toMatchObject(empty);
    expect(draftFor("custom", { ...saved, own: false })).toMatchObject(empty);
  });
});

describe("keepsKey", () => {
  it("asks for the key again when the provider or its address changes", () => {
    const draft = draftFor("custom", saved);
    expect(keepsKey(draft, saved)).toBe(true);
    expect(keepsKey({ ...draft, baseUrl: "https://other.example" }, saved)).toBe(false);
    expect(keepsKey(draftFor("kimi", saved), saved)).toBe(false);
  });
});

describe("toPutModels", () => {
  it("sends what is filled in, and prices only for models still named", () => {
    const draft = { ...draftFor("custom", saved), overrides: { judge: " ", heal: " big " } };
    expect(namedModels(draft)).toEqual(["big"]);
    expect(toPutModels(draft)).toEqual({
      provider: "custom",
      base_url: "https://models.example",
      model: "big",
      overrides: { heal: "big" },
      prices: { big: { input: "1", output: "2" } },
    });
  });
});
